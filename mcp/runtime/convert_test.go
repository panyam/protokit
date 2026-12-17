package runtime

import (
	"encoding/json"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestBindProto(t *testing.T) {
	t.Run("valid JSON", func(t *testing.T) {
		// structpb.Struct is a regular proto message with a fields map.
		// protojson accepts it as a plain JSON object.
		msg := &structpb.Struct{}
		err := BindProto(json.RawMessage(`{"name": "test"}`), msg)
		require.NoError(t, err)
		assert.Contains(t, msg.Fields, "name")
		assert.Equal(t, "test", msg.Fields["name"].GetStringValue())
	})
	t.Run("empty args", func(t *testing.T) {
		msg := &structpb.Struct{}
		err := BindProto(nil, msg)
		require.NoError(t, err)
	})
	t.Run("null args", func(t *testing.T) {
		msg := &structpb.Struct{}
		err := BindProto(json.RawMessage(`null`), msg)
		require.NoError(t, err)
	})
	t.Run("invalid JSON", func(t *testing.T) {
		msg := &structpb.Struct{}
		err := BindProto(json.RawMessage(`{not json}`), msg)
		assert.Error(t, err)
	})
}

func TestProtoTextResult(t *testing.T) {
	msg := structpb.NewStringValue("hello")
	result, err := ProtoTextResult(msg)
	require.NoError(t, err)
	assert.False(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Contains(t, result.Content[0].Text, "hello")
}

func TestProtoStructuredResult(t *testing.T) {
	// Use a Struct so protojson emits a JSON object (not a scalar).
	msg, _ := structpb.NewStruct(map[string]any{"count": 42})
	result, err := ProtoStructuredResult(msg)
	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.NotNil(t, result.StructuredContent)
	m, ok := result.StructuredContent.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(42), m["count"])
}

func TestProtoResourceResult(t *testing.T) {
	msg := wrapperspb.String("data")
	result, err := ProtoResourceResult(msg, "test://resource", "application/json")
	require.NoError(t, err)
	require.Len(t, result.Contents, 1)
	assert.Equal(t, "test://resource", result.Contents[0].URI)
	assert.Equal(t, "application/json", result.Contents[0].MimeType)
	assert.Contains(t, result.Contents[0].Text, "data")
}

// TestProtoResourceResult_NonJSON verifies that non-JSON MIME types extract
// raw content from a single-string-field message instead of JSON-wrapping.
func TestProtoResourceResult_NonJSON(t *testing.T) {
	msg := wrapperspb.String("<div>hello</div>")
	result, err := ProtoResourceResult(msg, "test://slide", "text/html")
	require.NoError(t, err)
	require.Len(t, result.Contents, 1)
	assert.Equal(t, "text/html", result.Contents[0].MimeType)
	// Should be raw HTML, not {"value":"<div>hello</div>"}
	assert.Equal(t, "<div>hello</div>", result.Contents[0].Text)
}

// TestProtoResourceResult_NonJSON_MultiField verifies that non-JSON resources
// whose one field isn't a string fall back to JSON serialization.
func TestProtoResourceResult_NonJSON_MultiField(t *testing.T) {
	msg := wrapperspb.Int32(42)
	result, err := ProtoResourceResult(msg, "test://num", "text/plain")
	require.NoError(t, err)
	require.Len(t, result.Contents, 1)
	assert.Contains(t, result.Contents[0].Text, "42")
}

func TestProtoPromptResult(t *testing.T) {
	msg := wrapperspb.String("hello world")
	result, err := ProtoPromptResult(msg)
	require.NoError(t, err)
	require.Len(t, result.Messages, 1)
	assert.Equal(t, "assistant", result.Messages[0].Role)
	assert.Equal(t, "text", result.Messages[0].Content.Type)
	assert.Contains(t, result.Messages[0].Content.Text, "hello world")
}

// TestBindPromptArgs verifies that BindPromptArgs populates a proto message
// from prompt argument values (map[string]any). Uses structpb.Struct since
// protojson treats it as a plain JSON object — matching how real request
// messages behave.
func TestBindPromptArgs(t *testing.T) {
	msg := &structpb.Struct{}
	err := BindPromptArgs(map[string]any{
		"topic":  "testing",
		"length": float64(100),
	}, msg)
	require.NoError(t, err)
	assert.Equal(t, "testing", msg.Fields["topic"].GetStringValue())
	assert.Equal(t, float64(100), msg.Fields["length"].GetNumberValue())
}

// TestBindPromptArgsEmpty verifies that empty args is a no-op.
func TestBindPromptArgsEmpty(t *testing.T) {
	msg := &structpb.Struct{}
	err := BindPromptArgs(map[string]any{}, msg)
	require.NoError(t, err)
	assert.Nil(t, msg.Fields)
}

// TestProtoSummaryStructuredResult verifies that ProtoSummaryStructuredResult
// renders a summary template from response fields and returns structured content.
func TestProtoSummaryStructuredResult(t *testing.T) {
	msg, err := structpb.NewStruct(map[string]any{
		"name":    "Alice",
		"version": float64(3),
	})
	require.NoError(t, err)

	result, rErr := ProtoSummaryStructuredResult(msg, "User {name} updated (v{version})")
	require.NoError(t, rErr)
	assert.False(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "User Alice updated (v3)", result.Content[0].Text)
	assert.NotNil(t, result.StructuredContent)
}

// TestBindParams verifies that BindParams populates proto fields from a
// string map via protokit's PopulateFromMap.
func TestBindParams(t *testing.T) {
	t.Run("populates string field", func(t *testing.T) {
		msg := wrapperspb.String("")
		err := BindParams(map[string]string{"value": "hello"}, msg)
		require.NoError(t, err)
		assert.Equal(t, "hello", msg.GetValue())
	})

	t.Run("empty map is no-op", func(t *testing.T) {
		msg := wrapperspb.String("original")
		err := BindParams(map[string]string{}, msg)
		require.NoError(t, err)
		assert.Equal(t, "original", msg.GetValue())
	})
}

func TestBindElicitResult(t *testing.T) {
	msg, err := BindElicitResult[structpb.Struct](map[string]any{"approved": true})
	require.NoError(t, err)
	assert.True(t, msg.Fields["approved"].GetBoolValue())

	empty, err := BindElicitResult[structpb.Struct](nil)
	require.NoError(t, err)
	assert.Nil(t, empty.Fields)
}
