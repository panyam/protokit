package tests

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	edgev1 "github.com/panyam/protokit/mcp/tests/gen/go/edgecases/v1"
	exprpb "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
	"google.golang.org/protobuf/proto"
)

// edgeImpl records the request each edgecases tool hands it.
type edgeImpl struct{ got proto.Message }

func (e *edgeImpl) record(m proto.Message) (*edgev1.Empty, error) {
	e.got = m
	return &edgev1.Empty{}, nil
}

func (e *edgeImpl) Scalars(_ context.Context, r *edgev1.ScalarsRequest) (*edgev1.Empty, error) {
	return e.record(r)
}
func (e *edgeImpl) Collections(_ context.Context, r *edgev1.CollectionsRequest) (*edgev1.Empty, error) {
	return e.record(r)
}
func (e *edgeImpl) WellKnown(_ context.Context, r *edgev1.WellKnownRequest) (*edgev1.Empty, error) {
	return e.record(r)
}
func (e *edgeImpl) Nested(_ context.Context, r *edgev1.Level1) (*edgev1.Empty, error) {
	return e.record(r)
}
func (e *edgeImpl) Evaluate(_ context.Context, r *exprpb.Expr) (*edgev1.Empty, error) {
	return e.record(r)
}
func (e *edgeImpl) Hostile(_ context.Context, r *edgev1.HostileRequest) (*edgev1.Empty, error) {
	return e.record(r)
}

// edgeTools registers the edgecases tools on a recorder and returns them by name.
func edgeTools(t testing.TB) (map[string]runtime.Tool, *edgeImpl) {
	t.Helper()
	impl := &edgeImpl{}
	srv := &recorder{}
	require.NoError(t, edgev1.RegisterEdgeCasesMCP(srv, impl))
	tools := map[string]runtime.Tool{}
	for _, tool := range srv.tools {
		tools[tool.Name] = tool
	}
	return tools, impl
}

// edgeSeeds are tool arguments a model could plausibly send, and some it shouldn't. The first
// three come from #47.
var edgeSeeds = []struct{ tool, args string }{
	{"edge_scalars", `{"f_int32":"12"}`},
	{"edge_collections", `{"r_string":null}`},
	{"edge_collections", `{"m_int32":{1:"a"}}`},
	{"edge_collections", `{"m_int32":{"1":"a"},"m_bool":{"true":"9"},"m_uint32":{"4294967295":"AAE="}}`},
	{"edge_collections", `{"m_bool":{"yes":1}}`},
	{"edge_scalars", `{"f_int32":12.5}`},
	{"edge_scalars", `{"f_uint64":"-1"}`},
	{"edge_scalars", `{"f_double":"NaN","f_float":"-Infinity","f_bytes":"not base64!"}`},
	{"edge_scalars", `{"f_enum":"COLOR_NOPE","o_enum":7}`},
	{"edge_scalars", `{"f_int32":3,"fInt32":4}`},
	{"edge_well_known", `{"any":{"@type":"type.googleapis.com/nope.Nope"}}`},
	{"edge_well_known", `{"any":{"@type":"type.googleapis.com/google.protobuf.Duration","value":"1s"}}`},
	{"edge_well_known", `{"timestamp":"10000-01-01T00:00:00Z","duration":"1e400s"}`},
	{"edge_well_known", `{"value":{"a":[1,{"b":null}]},"struct":[],"field_mask":"a.b,C_d"}`},
	{"edge_well_known", `{"w_int64":"9223372036854775808","w_bytes":null,"m_value":{"k":null}}`},
	{"edge_nested", `{"level2":{"level3":{"level4":{"level5":{"back":[{"text":"x","leaf":{}}]}}}}}`},
	{"edge_evaluate", strings.Repeat(`{"call_expr":{"target":`, 200) + `{}` + strings.Repeat(`}}`, 200)},
	{"edge_evaluate", strings.Repeat(`{"list_expr":{"elements":[`, 20000) + strings.Repeat(`]}}`, 20000)},
	{"edge_hostile", "{\"quoted\":\"\\u0000\\ud800\",\"path\":\"\xff\xfe\"}"},
	{"edge_hostile", `[]`},
	{"edge_hostile", `null`},
	{"edge_hostile", ``},
	{"edge_hostile", `{"quoted":"a"} trailing`},
}

// FuzzToolArguments sends arbitrary arguments to each edgecases tool. Whatever arrives, a tool
// either reaches the implementation or returns an error result, and never panics (#47). go
// test runs the seeds. make fuzz-mcp runs the fuzzer.
func FuzzToolArguments(f *testing.F) {
	tools, impl := edgeTools(f)
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	sort.Strings(names)
	index := map[string]uint8{}
	for i, name := range names {
		index[name] = uint8(i)
	}
	for _, s := range edgeSeeds {
		i, ok := index[s.tool]
		require.True(f, ok, "seed for unknown tool "+s.tool)
		f.Add(i, []byte(s.args))
	}
	f.Fuzz(func(t *testing.T, which uint8, args []byte) {
		tool := tools[names[int(which)%len(names)]]
		impl.got = nil
		res, err := tool.Handler(context.Background(), json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s returned a Go error, want an error result: %v", tool.Name, err)
		}
		if res.IsError == (impl.got != nil) {
			t.Fatalf("%s: IsError=%v, reached implementation=%v", tool.Name, res.IsError, impl.got != nil)
		}
	})
}
