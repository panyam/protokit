package tests

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/panyam/protokit/mcp/gosdk"
	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

// goSDKClient registers bookService on a go-sdk server through the gosdk adapter, and returns
// a go-sdk client connected to it in memory. version pins the protocol, or is empty for
// go-sdk's latest.
func goSDKClient(t *testing.T, version string, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	var sopts *mcp.ServerOptions
	if version != "" {
		sopts = &mcp.ServerOptions{SupportedProtocolVersions: []string{version}}
	}
	srv, adapter := gosdk.NewServer(&mcp.Implementation{Name: "books", Version: "v0"}, sopts)
	registerAll(t, adapter)

	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	require.NoError(t, err)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "v0"}, opts).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Wait()
	})
	return cs
}

// pick returns v as generic JSON, keeping only keys when any are given.
func pick(t *testing.T, v any, keys ...string) map[string]any {
	t.Helper()
	m := normalize(t, v).(map[string]any)
	if len(keys) == 0 {
		return m
	}
	out := map[string]any{}
	for _, k := range keys {
		if val, ok := m[k]; ok {
			out[k] = val
		}
	}
	return out
}

// TestGoSDKListsMatchMCPKit checks that a go-sdk client lists what mcpkit's generator
// registered for the same proto. testdata/mcpkit_lists.json holds mcpkit's */list results.
// Tools keep the keys that file has. go-sdk also sends annotations.
func TestGoSDKListsMatchMCPKit(t *testing.T) {
	raw, err := os.ReadFile("testdata/mcpkit_lists.json")
	require.NoError(t, err)
	var want map[string]any
	require.NoError(t, json.Unmarshal(raw, &want))

	cs := goSDKClient(t, "", nil)
	ctx := context.Background()
	got := map[string]any{}

	tools, err := cs.ListTools(ctx, nil)
	require.NoError(t, err)
	var list []any
	for _, tool := range tools.Tools {
		list = append(list, pick(t, tool, "name", "description", "inputSchema", "outputSchema"))
	}
	got["tools"] = list

	resources, err := cs.ListResources(ctx, nil)
	require.NoError(t, err)
	list = []any{}
	for _, r := range resources.Resources {
		list = append(list, pick(t, r))
	}
	got["resources"] = list

	templates, err := cs.ListResourceTemplates(ctx, nil)
	require.NoError(t, err)
	list = nil
	for _, r := range templates.ResourceTemplates {
		list = append(list, pick(t, r))
	}
	got["resourceTemplates"] = list

	prompts, err := cs.ListPrompts(ctx, nil)
	require.NoError(t, err)
	list = nil
	for _, p := range prompts.Prompts {
		list = append(list, pick(t, p))
	}
	got["prompts"] = list

	// go-sdk lists in order of name or URI. mcpkit listed in registration order.
	for key, id := range map[string]string{"tools": "name", "resources": "uri", "resourceTemplates": "uriTemplate", "prompts": "name"} {
		assert.Equal(t, sortBy(t, want[key], id), sortBy(t, got[key], id), key)
	}
}

// sortBy returns list as generic JSON, sorted by each item's id key.
func sortBy(t *testing.T, list any, id string) []any {
	t.Helper()
	items, _ := normalize(t, list).([]any)
	sort.Slice(items, func(i, j int) bool {
		return items[i].(map[string]any)[id].(string) < items[j].(map[string]any)[id].(string)
	})
	return items
}

func TestGoSDKToolCall(t *testing.T) {
	cs := goSDKClient(t, "", nil)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "books_search",
		Arguments: map[string]any{"query": "go", "max_results": 2, "genre": "programming"},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.Equal(t, "Found 2 books matching query", res.Content[0].(*mcp.TextContent).Text)
	structured := normalize(t, res.StructuredContent).(map[string]any)
	assert.Equal(t, float64(2), structured["total"])
	assert.Len(t, structured["results"], 2)

	bad, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "books_search", Arguments: map[string]any{"max_results": "many"}})
	require.NoError(t, err)
	assert.True(t, bad.IsError)
	assert.Contains(t, bad.Content[0].(*mcp.TextContent).Text, `"many"`)
}

func TestGoSDKResourceTemplateRead(t *testing.T) {
	cs := goSDKClient(t, "", nil)
	ctx := context.Background()
	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "book://1"})
	require.NoError(t, err)
	require.Len(t, res.Contents, 1)
	assert.Equal(t, "book://1", res.Contents[0].URI)
	assert.Equal(t, "application/json", res.Contents[0].MIMEType)
	assert.Contains(t, res.Contents[0].Text, `"title":"The Go Programming Language"`)

	_, err = cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "book://9"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `book "9" not found`)
}

func TestGoSDKPromptGet(t *testing.T) {
	cs := goSDKClient(t, "", nil)
	res, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "books_summarize", Arguments: map[string]string{"book_id": "1", "style": "brief"}})
	require.NoError(t, err)
	require.Len(t, res.Messages, 1)
	assert.Equal(t, mcp.Role("assistant"), res.Messages[0].Role)
	assert.Equal(t, map[string]any{"summary": "Book 1 in brief style"}, parseJSON(t, res.Messages[0].Content.(*mcp.TextContent).Text))
}

func TestGoSDKCompletions(t *testing.T) {
	cs := goSDKClient(t, "", nil)
	ctx := context.Background()
	for _, ref := range []*mcp.CompleteReference{
		{Type: "ref/prompt", Name: "books_summarize"},
		{Type: "ref/resource", URI: "book://{book_id}"},
	} {
		res, err := cs.Complete(ctx, &mcp.CompleteParams{Ref: ref, Argument: mcp.CompleteParamsArgument{Name: "book_id", Value: "2"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"2"}, res.Completion.Values, ref.Type)
	}
}

// TestGoSDKReview runs books_review, whose rpc carries mcp_sampling and mcp_elicit, against a
// go-sdk client that answers both. 2026-07-28 sends the requests back to the client in the
// result. 2025-11-25 has go-sdk send them to the client during the call.
func TestGoSDKReview(t *testing.T) {
	for _, version := range []string{"2026-07-28", "2025-11-25"} {
		t.Run(version, func(t *testing.T) {
			var sampled *mcp.CreateMessageParams
			var elicited *mcp.ElicitParams
			cs := goSDKClient(t, version, &mcp.ClientOptions{
				CreateMessageHandler: func(_ context.Context, req *mcp.CreateMessageRequest) (*mcp.CreateMessageResult, error) {
					sampled = req.Params
					return &mcp.CreateMessageResult{Role: "assistant", Model: "test", Content: &mcp.TextContent{Text: "A fine book."}}, nil
				},
				ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
					elicited = req.Params
					return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"approved": true}}, nil
				},
			})
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "books_review", Arguments: map[string]any{"book_id": "1"}})
			require.NoError(t, err)
			require.False(t, res.IsError, res.Content)
			assert.Equal(t, map[string]any{"review": "A fine book.", "approved": true}, parseJSON(t, res.Content[0].(*mcp.TextContent).Text))

			require.NotNil(t, sampled)
			assert.Equal(t, "You are a literary critic. Write concise, insightful book reviews.", sampled.SystemPrompt)
			assert.Equal(t, int64(300), sampled.MaxTokens)
			assert.Equal(t, "thisServer", sampled.IncludeContext)
			assert.Equal(t, 0.9, sampled.ModelPreferences.IntelligencePriority)
			require.NotNil(t, elicited)
			assert.Equal(t, "Approve this review?", elicited.Message)
		})
	}
}
