package runtime

import (
	"encoding/json"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"google.golang.org/protobuf/types/known/apipb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// TestNormalizeFastPath checks that a message with nothing a profile rewrites passes its
// arguments through as the same bytes, without decoding them.
func TestNormalizeFastPath(t *testing.T) {
	args := json.RawMessage(`{"value": "x",   "extra": [1]}`)
	out, err := NormalizeArgs(args, (&wrapperspb.StringValue{}).ProtoReflect().Descriptor())
	require.NoError(t, err)
	assert.Equal(t, string(args), string(out))
	assert.False(t, needsNormalizing((&apipb.Method{}).ProtoReflect().Descriptor()))
	assert.True(t, needsNormalizing((&structpb.Value{}).ProtoReflect().Descriptor()))
}

// TestNormalizeStructFields checks Struct's map, sent as {key, value} entries, and a Value
// sent as JSON text or as a plain string.
func TestNormalizeStructFields(t *testing.T) {
	md := (&structpb.Struct{}).ProtoReflect().Descriptor()
	out, err := NormalizeArgs(json.RawMessage(`{"fields":[{"key":"a","value":"{\"numberValue\":1}"}]}`), md)
	require.NoError(t, err)
	assert.Equal(t, `{"fields":{"a":{"numberValue":1}}}`, string(out))

	// A Value's string that doesn't parse as JSON stays a string.
	vmd := (&structpb.ListValue{}).ProtoReflect().Descriptor()
	out, err = NormalizeArgs(json.RawMessage(`{"values":["hello","[1,2]"]}`), vmd)
	require.NoError(t, err)
	assert.Equal(t, `{"values":["hello",[1,2]]}`, string(out))
}
