package gosdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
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

func TestSupports(t *testing.T) {
	_, a := newServer()
	assert.True(t, a.Supports(runtime.FeatureElicitation))
	assert.True(t, a.Supports(runtime.FeatureSampling))
	assert.False(t, a.Supports(runtime.Feature("tasks")))
}

// protocols are the two paths elicitation and sampling take. On 2026-07-28 the client gets the
// input requests and calls again. On 2025-11-25 go-sdk sends them to the client itself and
// calls the handler again.
var protocols = []string{"2026-07-28", "2025-11-25"}

func pinnedServer(version string) (*mcp.Server, *gosdk.Server) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{version}})
	return srv, gosdk.New(srv)
}

// answeringClient handles sampling and elicitation, and records what the server asked.
type answeringClient struct {
	mu       sync.Mutex
	sampled  []*mcp.CreateMessageParams
	elicited []*mcp.ElicitParams
	progress []*mcp.ProgressNotificationParams
}

func (c *answeringClient) options() *mcp.ClientOptions {
	return &mcp.ClientOptions{
		CreateMessageHandler: func(_ context.Context, req *mcp.CreateMessageRequest) (*mcp.CreateMessageResult, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.sampled = append(c.sampled, req.Params)
			return &mcp.CreateMessageResult{Role: "assistant", Model: "test-model", Content: &mcp.TextContent{Text: "A fine book."}}, nil
		},
		ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.elicited = append(c.elicited, req.Params)
			return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"approved": true}}, nil
		},
		ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.progress = append(c.progress, req.Params)
		},
	}
}

// review samples, then elicits, through the runtime helpers, as the generated ReviewBook
// handler does. runs counts its runs, and waits counts the ErrInputRequired errors it got.
func review(runs, waits *int) runtime.ToolHandler {
	return func(ctx context.Context, _ json.RawMessage) (runtime.ToolResult, error) {
		*runs++
		if err := runtime.ReportProgress(ctx, 1, 2, "sampling"); err != nil {
			return runtime.ToolResult{}, err
		}
		sampled, err := runtime.Sample(ctx, runtime.SamplingRequest{
			Messages:         []runtime.SamplingMessage{{Role: "user", Content: runtime.Content{Type: "text", Text: "Review book 1"}}},
			SystemPrompt:     "You are a critic.",
			MaxTokens:        300,
			IncludeContext:   "thisServer",
			ModelPreferences: &runtime.ModelPreferences{IntelligencePriority: runtime.Float64(0.9)},
		})
		if errors.Is(err, gosdk.ErrInputRequired) {
			*waits++
		}
		if err != nil {
			return runtime.ErrorResult(err.Error()), nil
		}
		answer, err := runtime.Elicit(ctx, runtime.ElicitRequest{
			Message:         "Approve this review?",
			RequestedSchema: json.RawMessage(`{"type":"object","properties":{"approved":{"type":"boolean"}}}`),
		})
		if errors.Is(err, gosdk.ErrInputRequired) {
			*waits++
		}
		if err != nil {
			return runtime.ErrorResult(err.Error()), nil
		}
		text := sampled.Model + ": " + sampled.Content.Text + " / " + answer.Action
		if answer.Content["approved"] == true {
			text += " approved"
		}
		return runtime.ToolResult{Content: []runtime.Content{{Type: "text", Text: text}}}, nil
	}
}

// TestToolSession runs a tool that samples, elicits and reports progress, against a go-sdk
// client that handles all three, on both protocol paths.
func TestToolSession(t *testing.T) {
	for _, version := range protocols {
		t.Run(version, func(t *testing.T) {
			srv, a := pinnedServer(version)
			var runs, waits int
			require.NoError(t, runtime.AddTools(a, runtime.Tool{
				Name:        "review",
				InputSchema: json.RawMessage(objectSchema),
				Needs:       []runtime.Feature{runtime.FeatureElicitation, runtime.FeatureSampling},
				Handler:     review(&runs, &waits),
			}))
			client := &answeringClient{}
			cs := connect(t, srv, client.options())
			params := &mcp.CallToolParams{Name: "review"}
			params.SetProgressToken("tok-1")
			res, err := cs.CallTool(context.Background(), params)
			require.NoError(t, err)
			require.False(t, res.IsError, res.Content)
			assert.Equal(t, "test-model: A fine book. / accept approved", res.Content[0].(*mcp.TextContent).Text)

			// One run asks for the sample, one for the approval, and one finishes.
			assert.Equal(t, 3, runs)
			assert.Equal(t, 2, waits)

			client.mu.Lock()
			defer client.mu.Unlock()
			require.Len(t, client.sampled, 1)
			sampled := client.sampled[0]
			assert.Equal(t, "You are a critic.", sampled.SystemPrompt)
			assert.Equal(t, int64(300), sampled.MaxTokens)
			assert.Equal(t, "thisServer", sampled.IncludeContext)
			assert.Equal(t, 0.9, sampled.ModelPreferences.IntelligencePriority)
			require.Len(t, sampled.Messages, 1)
			assert.Equal(t, "Review book 1", sampled.Messages[0].Content.(*mcp.TextContent).Text)

			require.Len(t, client.elicited, 1)
			assert.Equal(t, "Approve this review?", client.elicited[0].Message)
			assert.Contains(t, jsonOf(t, client.elicited[0].RequestedSchema).(map[string]any)["properties"], "approved")
		})
	}
}

// TestToolProgress checks that progress goes out with the request's progress token.
func TestToolProgress(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "slow",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(ctx context.Context, _ json.RawMessage) (runtime.ToolResult, error) {
			return runtime.ToolResult{}, runtime.ReportProgress(ctx, 1, 2, "halfway")
		},
	}))
	client := &answeringClient{}
	cs := connect(t, srv, client.options())
	params := &mcp.CallToolParams{Name: "slow"}
	params.SetProgressToken("tok-1")
	_, err := cs.CallTool(context.Background(), params)
	require.NoError(t, err)
	// Without a token the tool sends nothing.
	_, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "slow"})
	require.NoError(t, err)

	deadline := time.Now().Add(5 * time.Second)
	for {
		client.mu.Lock()
		n := len(client.progress)
		client.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	require.Len(t, client.progress, 1)
	p := client.progress[0]
	assert.Equal(t, "tok-1", p.ProgressToken)
	assert.Equal(t, 1.0, p.Progress)
	assert.Equal(t, 2.0, p.Total)
	assert.Equal(t, "halfway", p.Message)
}

// TestResourceElicits checks that a resource handler can elicit too. go-sdk retries
// resources/read as it does tools/call.
func TestResourceElicits(t *testing.T) {
	for _, version := range protocols {
		t.Run(version, func(t *testing.T) {
			srv, a := pinnedServer(version)
			require.NoError(t, a.AddResource(runtime.Resource{
				URI:  "books://secret",
				Name: "secret",
				Handler: func(ctx context.Context, uri string) (runtime.ResourceResult, error) {
					answer, err := runtime.Elicit(ctx, runtime.ElicitRequest{Message: "Show it?"})
					if err != nil {
						return runtime.ResourceResult{}, err
					}
					return runtime.ResourceResult{Contents: []runtime.ResourceContent{{URI: uri, Text: answer.Action}}}, nil
				},
			}))
			client := &answeringClient{}
			res, err := connect(t, srv, client.options()).ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "books://secret"})
			require.NoError(t, err)
			assert.Equal(t, "accept", res.Contents[0].Text)
		})
	}
}

// TestElicitWithoutClientSupport checks that a client lacking elicitation fails the call,
// though registration passed.
func TestElicitWithoutClientSupport(t *testing.T) {
	for _, version := range protocols {
		t.Run(version, func(t *testing.T) {
			srv, a := pinnedServer(version)
			require.NoError(t, a.AddTool(runtime.Tool{
				Name:        "ask",
				InputSchema: json.RawMessage(objectSchema),
				Handler: func(ctx context.Context, _ json.RawMessage) (runtime.ToolResult, error) {
					if _, err := runtime.Elicit(ctx, runtime.ElicitRequest{Message: "ok?"}); err != nil {
						return runtime.ErrorResult(err.Error()), nil
					}
					return runtime.ToolResult{}, nil
				},
			}))
			_, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "ask"})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "elicitation")
		})
	}
}

func TestBadRequestState(t *testing.T) {
	srv, a := newServer()
	require.NoError(t, a.AddTool(echoTool("echo")))
	_, err := connect(t, srv, nil).CallTool(context.Background(), &mcp.CallToolParams{Name: "echo", RequestState: "not json"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requestState")
}

// TestSessionAccessors checks that handlers get go-sdk's values back, and that only tool
// handlers report progress.
func TestSessionAccessors(t *testing.T) {
	srv, a := newServer()
	var toolSession, resourceSession *mcp.ServerSession
	var call *mcp.CallToolRequest
	var resourceHasCall bool
	var progressErr error
	require.NoError(t, a.AddTool(runtime.Tool{
		Name:        "peek",
		InputSchema: json.RawMessage(objectSchema),
		Handler: func(ctx context.Context, _ json.RawMessage) (runtime.ToolResult, error) {
			toolSession, _ = gosdk.ServerSession(ctx)
			call, _ = gosdk.CallToolRequest(ctx)
			return runtime.ToolResult{}, nil
		},
	}))
	require.NoError(t, a.AddResource(runtime.Resource{
		URI:  "books://catalog",
		Name: "catalog",
		Handler: func(ctx context.Context, uri string) (runtime.ResourceResult, error) {
			resourceSession, _ = gosdk.ServerSession(ctx)
			_, resourceHasCall = gosdk.CallToolRequest(ctx)
			progressErr = runtime.ReportProgress(ctx, 1, 1, "")
			return runtime.ResourceResult{Contents: []runtime.ResourceContent{{URI: uri}}}, nil
		},
	}))
	cs := connect(t, srv, nil)
	ctx := context.Background()
	_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "peek", Arguments: map[string]any{"q": "x"}})
	require.NoError(t, err)
	_, err = cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "books://catalog"})
	require.NoError(t, err)

	require.NotNil(t, toolSession)
	assert.True(t, toolSession == resourceSession, "both handlers see the one go-sdk session")
	require.NotNil(t, call)
	assert.Equal(t, "peek", call.Params.Name)
	assert.False(t, resourceHasCall)
	assert.True(t, errors.Is(progressErr, runtime.ErrUnsupported))

	_, ok := gosdk.ServerSession(context.Background())
	assert.False(t, ok)
}

func prefixCompletion(values ...string) runtime.CompletionHandler {
	return func(_ context.Context, _ runtime.CompletionRef, arg runtime.CompletionArgument) (runtime.CompletionResult, error) {
		var out []string
		for _, v := range values {
			if strings.HasPrefix(v, arg.Value) {
				out = append(out, v)
			}
		}
		return runtime.CompletionResult{Values: out, Total: len(out)}, nil
	}
}

func TestCompletions(t *testing.T) {
	srv, a := gosdk.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	require.NoError(t, runtime.AddCompletions(a, "BookService",
		runtime.Completion{RefType: "ref/prompt", RefName: "summarize", Handler: prefixCompletion("1", "2", "12")},
		runtime.Completion{RefType: "ref/resource", RefName: "books://{book_id}", Handler: prefixCompletion("3", "31")},
	))
	cs := connect(t, srv, nil)
	ctx := context.Background()
	complete := func(ref *mcp.CompleteReference, value string) mcp.CompletionResultDetails {
		t.Helper()
		res, err := cs.Complete(ctx, &mcp.CompleteParams{Ref: ref, Argument: mcp.CompleteParamsArgument{Name: "book_id", Value: value}})
		require.NoError(t, err)
		return res.Completion
	}

	got := complete(&mcp.CompleteReference{Type: "ref/prompt", Name: "summarize"}, "1")
	assert.Equal(t, []string{"1", "12"}, got.Values)
	assert.Equal(t, 2, got.Total)
	assert.Equal(t, []string{"31"}, complete(&mcp.CompleteReference{Type: "ref/resource", URI: "books://{book_id}"}, "31").Values)
	// A prompt with no registered completion gets no suggestions, as on mcpkit.
	assert.Equal(t, []string{}, complete(&mcp.CompleteReference{Type: "ref/prompt", Name: "other"}, "1").Values)
}

// TestCompletionsChain checks that a request the adapter has no completion for goes to the
// completion handler the caller set in ServerOptions.
func TestCompletionsChain(t *testing.T) {
	srv, a := gosdk.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, &mcp.ServerOptions{
		CompletionHandler: func(context.Context, *mcp.CompleteRequest) (*mcp.CompleteResult, error) {
			return &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: []string{"theirs"}}}, nil
		},
	})
	require.NoError(t, a.AddCompletion(runtime.Completion{RefType: "ref/prompt", RefName: "summarize", Handler: prefixCompletion("ours")}))
	cs := connect(t, srv, nil)
	ctx := context.Background()
	for name, want := range map[string]string{"summarize": "ours", "other": "theirs"} {
		res, err := cs.Complete(ctx, &mcp.CompleteParams{Ref: &mcp.CompleteReference{Type: "ref/prompt", Name: name}, Argument: mcp.CompleteParamsArgument{Name: "x"}})
		require.NoError(t, err)
		assert.Equal(t, []string{want}, res.Completion.Values, name)
	}
}

// TestNewServesNoCompletions checks that an adapter around a finished go-sdk server refuses
// completions as unsupported, so SkipUnsupported can skip them.
func TestNewServesNoCompletions(t *testing.T) {
	_, a := newServer()
	_, ok := any(a).(runtime.CompletionServer)
	assert.False(t, ok)
	err := runtime.AddCompletions(a, "BookService", runtime.Completion{RefType: "ref/prompt", RefName: "summarize"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, runtime.ErrUnsupported))
}

// TestCompletionSession checks that a completion handler gets the go-sdk session, and no
// elicitation, since completion/complete has no multi round-trip form.
func TestCompletionSession(t *testing.T) {
	srv, a := gosdk.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	var hasSession bool
	var elicitErr error
	require.NoError(t, a.AddCompletion(runtime.Completion{RefType: "ref/prompt", RefName: "summarize",
		Handler: func(ctx context.Context, _ runtime.CompletionRef, _ runtime.CompletionArgument) (runtime.CompletionResult, error) {
			_, hasSession = gosdk.ServerSession(ctx)
			_, elicitErr = runtime.Elicit(ctx, runtime.ElicitRequest{Message: "?"})
			return runtime.CompletionResult{}, nil
		}}))
	_, err := connect(t, srv, nil).Complete(context.Background(), &mcp.CompleteParams{Ref: &mcp.CompleteReference{Type: "ref/prompt", Name: "summarize"}, Argument: mcp.CompleteParamsArgument{Name: "x"}})
	require.NoError(t, err)
	assert.True(t, hasSession)
	assert.True(t, errors.Is(elicitErr, runtime.ErrUnsupported))
}
