package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// TestStructuredResultMatchesOutputSchema checks #43's promise: a structured_output tool
// declares its response message as outputSchema, and the structuredContent of a real call
// validates against it.
func TestStructuredResultMatchesOutputSchema(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	tool := srv.tool("books_search")
	require.True(t, len(tool.OutputSchema) > 0, "books_search has structured_output: true but no outputSchema")

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(tool.OutputSchema))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("output.json", doc))
	schema, err := c.Compile("output.json")
	require.NoError(t, err)

	result, err := tool.Handler(context.Background(), json.RawMessage(`{"genre":"programming"}`))
	require.NoError(t, err)
	require.NoError(t, schema.Validate(normalize(t, result.StructuredContent)))
}
