package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	casesv1 "github.com/panyam/protokit/mcp/tests/gen/go/schemacases/v1"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var update = flag.Bool("update", false, "rewrite testdata/schemas from the generated code")

type casesImpl struct{}

func (casesImpl) Comments(context.Context, *casesv1.CommentsRequest) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (casesImpl) Validated(context.Context, *casesv1.ValidatedRequest) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (casesImpl) Required(context.Context, *casesv1.RequiredRequest) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (casesImpl) Recursive(context.Context, *casesv1.Tree) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (casesImpl) Oneofs(context.Context, *casesv1.OneofsRequest) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}

// compile compiles a JSON Schema document. The compiler checks it against the 2020-12
// metaschema first.
func compile(t *testing.T, doc []byte) *jsonschema.Schema {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("schema.json", v))
	s, err := c.Compile("schema.json")
	require.NoError(t, err)
	return s
}

// TestSchemaCaseGoldens checks each #45 case's input schema against testdata/schemas, and
// against the JSON Schema 2020-12 metaschema. Run with -update to accept a change.
func TestSchemaCaseGoldens(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, casesv1.RegisterSchemaCasesMCP(srv, casesImpl{}))
	require.Len(t, srv.tools, 5)
	for _, tool := range srv.tools {
		t.Run(tool.Name, func(t *testing.T) {
			compile(t, tool.InputSchema)
			var pretty bytes.Buffer
			require.NoError(t, json.Indent(&pretty, tool.InputSchema, "", "  "))
			pretty.WriteByte('\n')
			path := filepath.Join("testdata", "schemas", tool.Name+".json")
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

// TestSchemaCasesAcceptAndReject runs sample inputs through the compiled schemas. Each
// rejected input breaks one rule a model could otherwise send to the server.
func TestSchemaCasesAcceptAndReject(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, casesv1.RegisterSchemaCasesMCP(srv, casesImpl{}))
	cases := []struct {
		tool, input string
		ok          bool
	}{
		{"cases_validated", `{"handle":"ada_l","page_size":10,"ratio":0.5,"status":"STATUS_DONE"}`, true},
		{"cases_validated", `{"handle":"ad"}`, false},
		{"cases_validated", `{"page_size":0}`, false},
		{"cases_validated", `{"ratio":1}`, false},
		{"cases_validated", `{"country":"US"}`, false},
		{"cases_validated", `{"tags":[]}`, false},
		{"cases_validated", `{"tags":["go","go"]}`, false},
		{"cases_validated", `{"status":"STATUS_UNSPECIFIED"}`, false},
		{"cases_required", `{"validated":"x","by_behavior":"y"}`, true},
		{"cases_required", `{"validated":"x"}`, false},
		{"cases_recursive", `{"root":{"name":"a","children":[{"name":"b","children":[{"name":"c"}]}]}}`, true},
		{"cases_recursive", `{"root":{"children":[{"children":[{"name":7}]}]}}`, false},
		{"cases_oneofs", `{"isbn":"123"}`, true},
		{"cases_oneofs", `{}`, true},
	}
	for _, c := range cases {
		var v any
		require.NoError(t, json.Unmarshal([]byte(c.input), &v))
		err := compile(t, srv.tool(c.tool).InputSchema).Validate(v)
		if c.ok {
			assert.NoError(t, err, c.tool+" "+c.input)
		} else {
			assert.Error(t, err, c.tool+" "+c.input)
		}
	}
}
