package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	casesv1 "github.com/panyam/protokit/mcp/tests/gen/go/schemacases/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type strictImpl struct{ got *casesv1.IngestRequest }

func (s *strictImpl) Ingest(_ context.Context, req *casesv1.IngestRequest) (*casesv1.Empty, error) {
	s.got = req
	return &casesv1.Empty{}, nil
}

var profiles = []runtime.Profile{runtime.OpenAI, runtime.Anthropic, runtime.Gemini}

// strictTools registers every schema case and the strict case under profile.
func strictTools(t *testing.T, profile runtime.Profile, impl *strictImpl) *recorder {
	t.Helper()
	srv := &recorder{}
	opt := runtime.StrictSchemas(profile)
	require.NoError(t, casesv1.RegisterSchemaCasesMCP(srv, casesImpl{}, opt))
	require.NoError(t, casesv1.RegisterStrictCasesMCP(srv, impl, opt))
	return srv
}

// TestStrictProfileGoldens keeps one golden per profile and tool in testdata/strict, and checks
// each schema against its provider's documented rules. Run with -update to accept a change.
func TestStrictProfileGoldens(t *testing.T) {
	for _, p := range profiles {
		srv := strictTools(t, p, &strictImpl{})
		for _, tool := range srv.tools {
			t.Run(p.Name+"/"+tool.Name, func(t *testing.T) {
				assert.Equal(t, p.Name, tool.Meta[runtime.ProfileMetaKey])
				var schema map[string]any
				require.NoError(t, json.Unmarshal(tool.InputSchema, &schema))
				for _, problem := range checkProfile(p, schema) {
					t.Error(problem)
				}
				if p.Name != runtime.Gemini.Name {
					compile(t, tool.InputSchema) // JSON Schema 2020-12; Gemini's nullable is OpenAPI 3.0
				}
				var pretty bytes.Buffer
				require.NoError(t, json.Indent(&pretty, tool.InputSchema, "", "  "))
				pretty.WriteByte('\n')
				path := filepath.Join("testdata", "strict", p.Name, tool.Name+".json")
				if *update {
					require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
					require.NoError(t, os.WriteFile(path, pretty.Bytes(), 0o644))
				}
				want, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, string(want), pretty.String())
			})
		}
	}
}

// checkProfile lists the ways schema breaks p's provider rules, as documented by each
// provider (see mcp/README.md § Strict schemas).
func checkProfile(p runtime.Profile, root map[string]any) []string {
	var problems []string
	bad := func(path, format string, args ...any) {
		problems = append(problems, path+": "+fmt.Sprintf(format, args...))
	}
	if root["type"] != "object" {
		bad("#", "root type is %v, want object", root["type"])
	}
	if _, ok := root["anyOf"]; ok {
		bad("#", "anyOf at the root")
	}
	forbidden := map[string][]string{
		runtime.OpenAI.Name: {"uniqueItems", "minProperties", "maxProperties", "const", "propertyNames", "contentEncoding", "allOf", "not", "oneOf"},
		runtime.Anthropic.Name: {"$ref", "$defs", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
			"minLength", "maxLength", "maxItems", "uniqueItems", "minProperties", "maxProperties", "propertyNames", "contentEncoding", "oneOf", "not"},
		runtime.Gemini.Name: {"$ref", "$defs", "additionalProperties", "const", "exclusiveMinimum", "exclusiveMaximum", "uniqueItems",
			"propertyNames", "contentEncoding", "oneOf", "allOf", "not"},
	}[p.Name]
	formats := map[string]map[string]bool{
		runtime.OpenAI.Name:    {"date-time": true, "time": true, "date": true, "duration": true, "email": true, "hostname": true, "ipv4": true, "ipv6": true, "uuid": true},
		runtime.Anthropic.Name: {"date-time": true, "time": true, "date": true, "duration": true, "email": true, "hostname": true, "uri": true, "ipv4": true, "ipv6": true, "uuid": true},
	}[p.Name]
	var walk func(path string, s map[string]any)
	walk = func(path string, s map[string]any) {
		for _, k := range forbidden {
			if _, ok := s[k]; ok {
				bad(path, "has %s", k)
			}
		}
		if f, ok := s["format"].(string); ok && formats != nil && !formats[f] {
			bad(path, "format %q", f)
		}
		if _, isArray := s["type"].([]any); isArray && p.Name == runtime.Gemini.Name {
			bad(path, "type array; Gemini takes one type")
		}
		if n, ok := s["minItems"].(float64); ok && p.Name == runtime.Anthropic.Name && n > 1 {
			bad(path, "minItems %v", n)
		}
		if props, ok := s["properties"].(map[string]any); ok {
			if p.Name != runtime.Gemini.Name && s["additionalProperties"] != false {
				bad(path, "object without additionalProperties: false")
			}
			if p.Name == runtime.OpenAI.Name {
				req := map[string]bool{}
				for _, r := range anySlice(s["required"]) {
					req[r.(string)] = true
				}
				for name := range props {
					if !req[name] {
						bad(path, "property %s not in required", name)
					}
				}
			}
			names := make([]string, 0, len(props))
			for name := range props {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				walk(path+"/"+name, props[name].(map[string]any))
			}
		}
		if items, ok := s["items"].(map[string]any); ok {
			walk(path+"[]", items)
		}
		for _, alt := range anySlice(s["anyOf"]) {
			walk(path+"|", alt.(map[string]any))
		}
		if defs, ok := s["$defs"].(map[string]any); ok {
			for name, d := range defs {
				walk("#/$defs/"+name, d.(map[string]any))
			}
		}
	}
	walk("#", root)
	return problems
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// TestStrictArgumentsRoundTrip sends the same request in protojson's shape and in the strict
// shape, under every profile, and checks the handler sees equal messages.
func TestStrictArgumentsRoundTrip(t *testing.T) {
	normal := `{"name":"widget","counts":{"a":1,"b":2},"attributes":{"color":"red","size":[1,2]},
		"extra":"plain text","parts":{"name":"root","children":[{"name":"leaf","children":[{"name":"deep","children":[{"name":"deeper"}]}]}]},
		"status":"STATUS_DONE","alias":"w","tags":["x","y"],"priority":3}`
	strict := `{"name":"widget","counts":[{"key":"a","value":1},{"key":"b","value":2}],"attributes":"{\"color\":\"red\",\"size\":[1,2]}",
		"extra":"plain text","parts":{"name":"root","children":[{"name":"leaf","children":["{\"name\":\"deep\",\"children\":[{\"name\":\"deeper\"}]}"]}]},
		"note":null,"status":"STATUS_DONE","alias":"w","tags":["x","y"],"priority":3}`

	var want casesv1.IngestRequest
	require.NoError(t, protojson.Unmarshal([]byte(normal), &want))
	for _, p := range profiles {
		for _, args := range []string{normal, strict} {
			impl := &strictImpl{}
			srv := strictTools(t, p, impl)
			res, err := srv.tool("strict_ingest").Handler(context.Background(), json.RawMessage(args))
			require.NoError(t, err)
			require.False(t, res.IsError, p.Name, res.Content)
			require.NotNil(t, impl.got)
			assert.True(t, proto.Equal(&want, impl.got), p.Name+": handler got "+protojson.Format(impl.got))
		}
	}
	// A whole list sent as one JSON string decodes too.
	whole := `{"parts":{"name":"root","children":"[{\"name\":\"leaf\"}]"}}`
	impl := &strictImpl{}
	srv := strictTools(t, runtime.Anthropic, impl)
	res, err := srv.tool("strict_ingest").Handler(context.Background(), json.RawMessage(whole))
	require.NoError(t, err)
	require.False(t, res.IsError, res.Content)
	assert.Equal(t, "leaf", impl.got.GetParts().GetChildren()[0].GetName())

	// Without a profile the strict shape is not protojson, so the rewrite does real work.
	assert.Error(t, protojson.Unmarshal([]byte(strict), &casesv1.IngestRequest{}))
}

// TestProfileCheckerCatchesDefaultSchemas runs checkProfile on the unrewritten schemas. Each
// profile must find problems there, so a passing golden means the rewrite fixed them.
func TestProfileCheckerCatchesDefaultSchemas(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, casesv1.RegisterSchemaCasesMCP(srv, casesImpl{}))
	require.NoError(t, casesv1.RegisterStrictCasesMCP(srv, &strictImpl{}))
	for _, p := range profiles {
		var problems []string
		for _, tool := range srv.tools {
			var schema map[string]any
			require.NoError(t, json.Unmarshal(tool.InputSchema, &schema))
			problems = append(problems, checkProfile(p, schema)...)
		}
		assert.True(t, len(problems) > 0, p.Name+": the checker found nothing wrong with the default schemas")
	}
}
