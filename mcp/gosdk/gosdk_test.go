package gosdk_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/panyam/protokit/mcp/gosdk"
	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
)

// connect serves srv over go-sdk's in-memory transport and returns a connected go-sdk client.
func connect(t *testing.T, srv *mcp.Server, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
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

func newServer() (*mcp.Server, *gosdk.Server) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	return srv, gosdk.New(srv)
}

// jsonOf returns v as generic JSON, so tests compare what goes on the wire.
func jsonOf(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

const objectSchema = `{"type":"object","properties":{"q":{"type":"string"}}}`

func echoTool(name string) runtime.Tool {
	return runtime.Tool{
		Name:        name,
		Description: "Echoes its arguments.",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(_ context.Context, args json.RawMessage) (runtime.ToolResult, error) {
			var v any
			if err := json.Unmarshal(args, &v); err != nil {
				return runtime.ToolResult{}, err
			}
			return runtime.ToolResult{Content: []runtime.Content{{Type: "text", Text: string(args)}}, StructuredContent: v}, nil
		},
	}
}

func TestToolListAndCall(t *testing.T) {
	srv, a := newServer()
	tool := echoTool("echo")
	tool.OutputSchema = json.RawMessage(`{"type":"object"}`)
	tool.Annotations = &runtime.ToolAnnotations{ReadOnlyHint: runtime.Bool(true), OpenWorldHint: runtime.Bool(false)}
	tool.Meta = map[string]any{"io.protokit/schemaProfile": "strict"}
	require.NoError(t, a.AddTool(tool))
	cs := connect(t, srv, nil)
	ctx := context.Background()

	list, err := cs.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list.Tools, 1)
	got := jsonOf(t, list.Tools[0]).(map[string]any)
	assert.Equal(t, "echo", got["name"])
	assert.Equal(t, "Echoes its arguments.", got["description"])
	assert.Equal(t, jsonOf(t, json.RawMessage(objectSchema)), got["inputSchema"])
	assert.Equal(t, map[string]any{"type": "object"}, got["outputSchema"])
	assert.Equal(t, map[string]any{"io.protokit/schemaProfile": "strict"}, got["_meta"])
	// idempotentHint is unset and goes out as false, the spec's default.
	assert.Equal(t, map[string]any{"readOnlyHint": true, "idempotentHint": false, "openWorldHint": false}, got["annotations"])

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"q": "go"}})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	require.Len(t, res.Content, 1)
	assert.Equal(t, `{"q":"go"}`, res.Content[0].(*mcp.TextContent).Text)
	assert.Equal(t, map[string]any{"q": "go"}, jsonOf(t, res.StructuredContent))
}

func TestToolWithoutAnnotationsOmitsThem(t *testing.T) {
	srv, a := newServer()
	tool := echoTool("echo")
	tool.Annotations = &runtime.ToolAnnotations{}
	require.NoError(t, a.AddTool(tool))
	list, err := connect(t, srv, nil).ListTools(context.Background(), nil)
	require.NoError(t, err)
	got := jsonOf(t, list.Tools[0]).(map[string]any)
	assert.NotContains(t, got, "annotations")
	assert.NotContains(t, got, "outputSchema")
	assert.NotContains(t, got, "_meta")
}

func TestToolErrorResult(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "fails",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(context.Context, json.RawMessage) (runtime.ToolResult, error) {
			return runtime.ErrorResult("no such book"), nil
		},
	}))
	res, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "fails"})
	require.NoError(t, err)
	assert.True(t, res.IsError)
	assert.Equal(t, "no such book", res.Content[0].(*mcp.TextContent).Text)
}

// TestToolHandlerErrorIsProtocolError checks the runtime contract: a returned error fails the
// call itself, rather than coming back as a result.
func TestToolHandlerErrorIsProtocolError(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "broken",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(context.Context, json.RawMessage) (runtime.ToolResult, error) {
			return runtime.ToolResult{}, assertErr("backend down")
		},
	}))
	_, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "broken"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "backend down")
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestToolTimeoutBoundsTheContext(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "slow",
		InputSchema: json.RawMessage(objectSchema),
		Timeout:     20 * time.Millisecond,
		Handler: func(ctx context.Context, _ json.RawMessage) (runtime.ToolResult, error) {
			select {
			case <-ctx.Done():
				return runtime.ErrorResult(ctx.Err().Error()), nil
			case <-time.After(5 * time.Second):
				return runtime.ErrorResult("no deadline"), nil
			}
		},
	}))
	res, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "slow"})
	require.NoError(t, err)
	assert.Equal(t, context.DeadlineExceeded.Error(), res.Content[0].(*mcp.TextContent).Text)
}

func TestToolImageContent(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "picture",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(context.Context, json.RawMessage) (runtime.ToolResult, error) {
			return runtime.ToolResult{Content: []runtime.Content{
				{Type: "image", Data: "aGVsbG8=", MimeType: "image/png"},
				{Type: "audio", Data: "aGk=", MimeType: "audio/wav"},
			}}, nil
		},
	}))
	res, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "picture"})
	require.NoError(t, err)
	require.Len(t, res.Content, 2)
	img := res.Content[0].(*mcp.ImageContent)
	assert.Equal(t, "hello", string(img.Data))
	assert.Equal(t, "image/png", img.MIMEType)
	audio := res.Content[1].(*mcp.AudioContent)
	assert.Equal(t, "hi", string(audio.Data))
}

// TestAddToolRefusal checks that a schema go-sdk refuses comes back as an error. go-sdk panics
// on it.
func TestAddToolRefusal(t *testing.T) {
	_, a := newServer()
	tool := echoTool("scalar")
	tool.InputSchema = json.RawMessage(`{"type":"string"}`)
	err := a.AddTool(tool)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `input schema must have type "object"`)
}

func TestResourceRead(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddResource(runtime.Resource{
		URI:         "books://catalog",
		Name:        "catalog",
		Description: "Every book.",
		MimeType:    "application/json",
		Handler: func(_ context.Context, uri string) (runtime.ResourceResult, error) {
			return runtime.ResourceResult{Contents: []runtime.ResourceContent{{URI: uri, MimeType: "application/json", Text: `[]`}}}, nil
		},
	}))
	cs := connect(t, srv, nil)
	ctx := context.Background()

	list, err := cs.ListResources(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list.Resources, 1)
	assert.Equal(t, map[string]any{"uri": "books://catalog", "name": "catalog", "description": "Every book.", "mimeType": "application/json"}, jsonOf(t, list.Resources[0]))

	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "books://catalog"})
	require.NoError(t, err)
	require.Len(t, res.Contents, 1)
	assert.Equal(t, "books://catalog", res.Contents[0].URI)
	assert.Equal(t, "[]", res.Contents[0].Text)
}

// TestResourceTemplateParams checks that the handler gets each template variable's value.
// go-sdk passes only the URI.
func TestResourceTemplateParams(t *testing.T) {
	srv, a := newServer()
	var got map[string]string
	require.NoError(t, a.AddResourceTemplate(runtime.ResourceTemplate{
		URITemplate: "books://{author}/{book_id}",
		Name:        "book",
		Handler: func(_ context.Context, uri string, params map[string]string) (runtime.ResourceResult, error) {
			got = params
			return runtime.ResourceResult{Contents: []runtime.ResourceContent{{URI: uri, Text: params["book_id"]}}}, nil
		},
	}))
	cs := connect(t, srv, nil)
	ctx := context.Background()

	list, err := cs.ListResourceTemplates(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list.ResourceTemplates, 1)
	assert.Equal(t, "books://{author}/{book_id}", list.ResourceTemplates[0].URITemplate)

	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "books://hofstadter/3"})
	require.NoError(t, err)
	assert.Equal(t, "3", res.Contents[0].Text)
	assert.Equal(t, map[string]string{"author": "hofstadter", "book_id": "3"}, got)
}

func TestResourceTemplateRefusal(t *testing.T) {
	_, a := newServer()
	err := a.AddResourceTemplate(runtime.ResourceTemplate{URITemplate: "books://{unclosed"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "books://{unclosed")
}

func TestPromptGet(t *testing.T) {
	srv, a := newServer()
	var got map[string]any
	require.NoError(t, runtime.AddPrompts(a, runtime.Prompt{
		Name:        "summarize",
		Description: "Summarizes a book.",
		Arguments:   []runtime.PromptArgument{{Name: "book_id", Required: true}, {Name: "style", Description: "brief or long"}},
		Handler: func(_ context.Context, args map[string]any) (runtime.PromptResult, error) {
			got = args
			return runtime.PromptResult{Description: "summary", Messages: []runtime.PromptMessage{
				{Role: "user", Content: runtime.Content{Type: "text", Text: "Summarize " + args["book_id"].(string)}},
			}}, nil
		},
	}))
	cs := connect(t, srv, nil)
	ctx := context.Background()

	list, err := cs.ListPrompts(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list.Prompts, 1)
	assert.Equal(t, map[string]any{
		"name":        "summarize",
		"description": "Summarizes a book.",
		"arguments": []any{
			map[string]any{"name": "book_id", "required": true},
			map[string]any{"name": "style", "description": "brief or long"},
		},
	}, jsonOf(t, list.Prompts[0]))

	res, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "summarize", Arguments: map[string]string{"book_id": "1", "style": "brief"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"book_id": "1", "style": "brief"}, got)
	assert.Equal(t, "summary", res.Description)
	require.Len(t, res.Messages, 1)
	assert.Equal(t, mcp.Role("user"), res.Messages[0].Role)
	assert.Equal(t, "Summarize 1", res.Messages[0].Content.(*mcp.TextContent).Text)
}
