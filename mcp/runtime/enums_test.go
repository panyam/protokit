package runtime

import (
	"encoding/json"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
)

// descriptorpb has enums in every position the check walks: a field (type), a repeated field
// (FieldOptions.targets) and nested messages (DescriptorProto.field).
func TestBindProtoRejectsUnknownEnumValues(t *testing.T) {
	for _, tt := range []struct{ args, want string }{
		{`{"type":"TYPE_NOPE"}`, `invalid value "TYPE_NOPE" for enum field type: want one of TYPE_DOUBLE, TYPE_FLOAT,`},
		{`{"type":"type_string"}`, `invalid value "type_string" for enum field type`},
		{`{"type":99}`, `invalid value 99 for enum field type`},
		{`{"options":{"targets":["TARGET_TYPE_FILE","NOPE"]}}`, `invalid value "NOPE" for enum field options.targets[1]`},
	} {
		err := BindProto(json.RawMessage(tt.args), &descriptorpb.FieldDescriptorProto{})
		require.Error(t, err, tt.args)
		assert.Contains(t, err.Error(), tt.want, tt.args)
	}
	err := BindProto(json.RawMessage(`{"field":[{"name":"a"},{"type":"TYPE_NOPE"}]}`), &descriptorpb.DescriptorProto{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "enum field field[1].type")
}

func TestBindProtoAcceptsKnownEnumValues(t *testing.T) {
	for _, args := range []string{
		`{"type":"TYPE_STRING"}`,
		`{"type":9}`,
		`{"type":null}`,
		`{"jsonName":"x","type":"TYPE_STRING","nope":"ignored"}`,
		`{"options":{"targets":["TARGET_TYPE_FILE"]}}`,
	} {
		msg := &descriptorpb.FieldDescriptorProto{}
		require.NoError(t, BindProto(json.RawMessage(args), msg), args)
	}
	msg := &descriptorpb.FieldDescriptorProto{}
	require.NoError(t, BindProto(json.RawMessage(`{"type":9}`), msg))
	assert.Equal(t, descriptorpb.FieldDescriptorProto_TYPE_STRING, msg.GetType())

	// Struct and Value have their own JSON forms, and a string in one is just a string.
	require.NoError(t, BindProto(json.RawMessage(`{"kind":"TYPE_NOPE"}`), &structpb.Struct{}))
}

func TestBindPromptArgsRejectsUnknownEnumValues(t *testing.T) {
	err := BindPromptArgs(map[string]any{"type": "TYPE_NOPE"}, &descriptorpb.FieldDescriptorProto{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid value "TYPE_NOPE" for enum field type`)
}

func TestBindElicitResultRejectsUnknownEnumValues(t *testing.T) {
	_, err := BindElicitResult[descriptorpb.FieldDescriptorProto](map[string]any{"label": "LABEL_NOPE"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid value "LABEL_NOPE" for enum field label`)
}
