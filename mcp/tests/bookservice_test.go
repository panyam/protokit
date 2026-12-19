package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	booksv1 "github.com/panyam/protokit/mcp/tests/gen/go/bookservice/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var catalog = []*booksv1.Book{
	{Id: "1", Title: "The Go Programming Language", Author: "donovan-kernighan", Genre: "programming", Year: 2015},
	{Id: "2", Title: "The Pragmatic Programmer", Author: "hunt-thomas", Genre: "programming", Year: 1999},
	{Id: "3", Title: "Gödel, Escher, Bach", Author: "hofstadter", Genre: "philosophy", Year: 1979},
}

// bookService implements every generated server interface over catalog.
type bookService struct{}

func (bookService) SearchBooks(_ context.Context, req *booksv1.SearchBooksRequest) (*booksv1.SearchBooksResponse, error) {
	var out []*booksv1.Book
	for _, b := range catalog {
		if req.Genre == "" || b.Genre == req.Genre {
			out = append(out, b)
		}
	}
	return &booksv1.SearchBooksResponse{Results: out, Total: int32(len(out))}, nil
}

func (bookService) ReviewBook(ctx context.Context, req *booksv1.ReviewBookRequest) (*booksv1.ReviewBookResponse, error) {
	sampled, err := booksv1.SampleForReviewBook(ctx, []runtime.SamplingMessage{
		{Role: "user", Content: runtime.Content{Type: "text", Text: "Review book " + req.BookId}},
	})
	if err != nil {
		return nil, err
	}
	approval, action, err := booksv1.ElicitReviewApproval(ctx, "Approve this review?")
	if err != nil {
		return nil, err
	}
	return &booksv1.ReviewBookResponse{Review: sampled.Content.Text, Approved: action == "accept" && approval.Approved}, nil
}

func (bookService) GetBook(_ context.Context, req *booksv1.GetBookRequest) (*booksv1.GetBookResponse, error) {
	for _, b := range catalog {
		if b.Id == req.BookId {
			return &booksv1.GetBookResponse{Book: b}, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "book %q not found", req.BookId)
}

func (bookService) GetAuthorBooks(_ context.Context, req *booksv1.GetAuthorBooksRequest) (*booksv1.GetAuthorBooksResponse, error) {
	var out []*booksv1.Book
	for _, b := range catalog {
		if b.Author == req.AuthorId {
			out = append(out, b)
		}
	}
	return &booksv1.GetAuthorBooksResponse{Books: out}, nil
}

func (bookService) SummarizeBook(_ context.Context, req *booksv1.SummarizeBookRequest) (*booksv1.SummarizeBookResponse, error) {
	return &booksv1.SummarizeBookResponse{Summary: "Book " + req.BookId + " in " + req.GetStyle() + " style"}, nil
}

func (bookService) RecommendBooks(_ context.Context, req *booksv1.RecommendBooksRequest) (*booksv1.RecommendBooksResponse, error) {
	return &booksv1.RecommendBooksResponse{Recommendations: catalog[:req.Count], Reasoning: req.Mood}, nil
}

func (bookService) CompleteBookId(_ context.Context, _ runtime.CompletionRef, arg runtime.CompletionArgument) (runtime.CompletionResult, error) {
	var values []string
	for _, b := range catalog {
		if strings.HasPrefix(b.Id, arg.Value) {
			values = append(values, b.Id)
		}
	}
	return runtime.CompletionResult{Values: values, Total: len(values)}, nil
}

// registerAll registers bookService the way mcpkit's bookservice example did.
func registerAll(t *testing.T, srv runtime.Server) {
	t.Helper()
	impl := bookService{}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, impl))
	require.NoError(t, booksv1.RegisterBookServiceMCPResources(srv, impl))
	require.NoError(t, booksv1.RegisterBookServiceMCPPrompts(srv, impl))
	require.NoError(t, booksv1.RegisterBookServiceMCPCompletions(srv, impl))
}

func normalize(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

// parseJSON decodes protojson output. protojson varies its spacing on purpose, so tests compare
// the parsed value, never the text.
func parseJSON(t *testing.T, text string) any {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal([]byte(text), &v), text)
	return v
}

// TestListsMatchMCPKit checks that the port registers what mcpkit's generator registered for
// the same proto. testdata/mcpkit_lists.json holds mcpkit's */list results.
func TestListsMatchMCPKit(t *testing.T) {
	raw, err := os.ReadFile("testdata/mcpkit_lists.json")
	require.NoError(t, err)
	var want map[string]any
	require.NoError(t, json.Unmarshal(raw, &want))
	delete(want, "_comment")

	srv := &completingRecorder{}
	registerAll(t, srv)
	got := normalize(t, srv.lists()).(map[string]any)
	for _, key := range []string{"tools", "resources", "resourceTemplates", "prompts"} {
		assert.Equal(t, want[key], got[key], key)
	}
}

func TestToolCallStructuredSummary(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	result, err := srv.tool("books_search").Handler(context.Background(), json.RawMessage(`{"query":"go","max_results":2,"genre":"programming"}`))
	require.NoError(t, err)
	assert.False(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "Found 2 books matching query", result.Content[0].Text)
	structured := normalize(t, result.StructuredContent).(map[string]any)
	assert.Equal(t, float64(2), structured["total"])
	assert.Len(t, structured["results"], 2)
}

func TestToolCallBadArguments(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	result, err := srv.tool("books_search").Handler(context.Background(), json.RawMessage(`{"max_results":"many"}`))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, `"many"`)
}

func TestResourceTemplateRead(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	read := srv.template("book://{book_id}").Handler
	result, err := read(context.Background(), "book://1", map[string]string{"book_id": "1"})
	require.NoError(t, err)
	require.Len(t, result.Contents, 1)
	assert.Equal(t, "book://1", result.Contents[0].URI)
	assert.Equal(t, "application/json", result.Contents[0].MimeType)
	assert.Contains(t, result.Contents[0].Text, `"title":"The Go Programming Language"`)

	_, err = read(context.Background(), "book://9", map[string]string{"book_id": "9"})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestPromptGet(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	result, err := srv.prompt("books_summarize").Handler(context.Background(), map[string]any{"book_id": "1", "style": "brief"})
	require.NoError(t, err)
	require.Len(t, result.Messages, 1)
	assert.Equal(t, "assistant", result.Messages[0].Role)
	assert.Equal(t, map[string]any{"summary": "Book 1 in brief style"}, parseJSON(t, result.Messages[0].Content.Text))
}

func TestCompletions(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	require.Len(t, srv.completions, 2)
	byRef := map[string]runtime.Completion{}
	for _, c := range srv.completions {
		byRef[c.RefType+" "+c.RefName] = c
	}
	c, ok := byRef["ref/prompt books_summarize"]
	require.True(t, ok)
	_, ok = byRef["ref/resource book://{book_id}"]
	require.True(t, ok)

	got, err := c.Handler(context.Background(), runtime.CompletionRef{Type: "ref/prompt", Name: "books_summarize"}, runtime.CompletionArgument{Name: "book_id", Value: "2"})
	require.NoError(t, err)
	assert.Equal(t, []string{"2"}, got.Values)

	other, err := c.Handler(context.Background(), runtime.CompletionRef{Type: "ref/prompt", Name: "books_summarize"}, runtime.CompletionArgument{Name: "style", Value: "b"})
	require.NoError(t, err)
	assert.Empty(t, other.Values)
}

// TestCompletionsNeedSupport checks that completion registration fails on an adapter without
// completion, and that the other registrations don't need it.
func TestCompletionsNeedSupport(t *testing.T) {
	srv := &recorder{}
	impl := bookService{}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, impl))
	err := booksv1.RegisterBookServiceMCPCompletions(srv, impl)
	require.Error(t, err)
	assert.True(t, errors.Is(err, runtime.ErrUnsupported))
	assert.Contains(t, err.Error(), "BookService")
}

// TestRegisterChecksSessionFeatures registers BookService on an adapter without sampling. The
// review tool uses sampling, so registration fails, and SkipUnsupported registers the rest.
func TestRegisterChecksSessionFeatures(t *testing.T) {
	srv := &recorder{lacks: map[runtime.Feature]bool{runtime.FeatureSampling: true}}
	err := booksv1.RegisterBookServiceMCP(srv, bookService{})
	require.Error(t, err)
	assert.True(t, errors.Is(err, runtime.ErrUnsupported))
	assert.Equal(t, `tool "books_review": needs sampling: not supported by this MCP adapter`, err.Error())

	srv = &recorder{lacks: map[runtime.Feature]bool{runtime.FeatureSampling: true}}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, bookService{}, runtime.SkipUnsupported()))
	var names []string
	for _, tool := range srv.tools {
		names = append(names, tool.Name)
	}
	assert.Contains(t, names, "books_search")
	assert.NotContains(t, names, "books_review")

	// Excluding the tool also avoids the check.
	srv = &recorder{lacks: map[runtime.Feature]bool{runtime.FeatureSampling: true}}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, bookService{}, runtime.ExcludeMethods("ReviewBook")))
}

func TestRegisterReportsARefusal(t *testing.T) {
	srv := &completingRecorder{}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, bookService{}))
	err := booksv1.RegisterBookServiceMCP(srv, bookService{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `tool "books_search"`)
}

// TestReviewUsesSamplingAndElicitation runs the tool whose rpc carries mcp_sampling and
// mcp_elicit, with a session that supports both.
func TestReviewUsesSamplingAndElicitation(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	s := &session{elicitAnswer: runtime.ElicitResult{Action: "accept", Content: map[string]any{"approved": true}}}
	ctx := runtime.WithSession(context.Background(), s)
	result, err := srv.tool("books_review").Handler(ctx, json.RawMessage(`{"book_id":"1"}`))
	require.NoError(t, err)
	require.False(t, result.IsError, result.Content)
	assert.Equal(t, map[string]any{"review": "A fine book.", "approved": true}, parseJSON(t, result.Content[0].Text))

	require.Len(t, s.sampled, 1)
	req := s.sampled[0]
	assert.Equal(t, "You are a literary critic. Write concise, insightful book reviews.", req.SystemPrompt)
	assert.Equal(t, 300, req.MaxTokens)
	assert.Equal(t, "thisServer", req.IncludeContext)
	require.NotNil(t, req.ModelPreferences)
	require.NotNil(t, req.ModelPreferences.IntelligencePriority)
	assert.Equal(t, 0.9, *req.ModelPreferences.IntelligencePriority)
	assert.Nil(t, req.ModelPreferences.SpeedPriority)

	require.Len(t, s.elicited, 1)
	assert.Equal(t, "Approve this review?", s.elicited[0].Message)
	var schema map[string]any
	require.NoError(t, json.Unmarshal(s.elicited[0].RequestedSchema, &schema))
	assert.Contains(t, schema["properties"], "approved")
}

// TestReviewWithoutSession checks that a handler reaching for sampling on an adapter without
// it gets a tool error naming the missing feature.
func TestReviewWithoutSession(t *testing.T) {
	srv := &completingRecorder{}
	registerAll(t, srv)
	result, err := srv.tool("books_review").Handler(context.Background(), json.RawMessage(`{"book_id":"1"}`))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "sampling: not supported")
}

type grpcClient struct{ err error }

func (c grpcClient) SearchBooks(ctx context.Context, req *booksv1.SearchBooksRequest, _ ...grpc.CallOption) (*booksv1.SearchBooksResponse, error) {
	if c.err != nil {
		return nil, c.err
	}
	return bookService{}.SearchBooks(ctx, req)
}

func (c grpcClient) ReviewBook(context.Context, *booksv1.ReviewBookRequest, ...grpc.CallOption) (*booksv1.ReviewBookResponse, error) {
	return nil, c.err
}

func TestForwardToGRPC(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, booksv1.ForwardBookServiceToGRPC(srv, grpcClient{}))
	result, err := srv.tool("books_search").Handler(context.Background(), json.RawMessage(`{"genre":"philosophy"}`))
	require.NoError(t, err)
	assert.Equal(t, "Found 1 books matching query", result.Content[0].Text)

	srv = &recorder{}
	require.NoError(t, booksv1.ForwardBookServiceToGRPC(srv, grpcClient{err: status.Error(codes.Unavailable, "backend down")}))
	result, err = srv.tool("books_search").Handler(context.Background(), nil)
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Equal(t, "backend down", result.Content[0].Text)
	assert.Equal(t, "Unavailable", normalize(t, result.StructuredContent).(map[string]any)["code"])
}

// connectClient returns a connect-go v2 client whose in-process server answers SearchBooks with
// bookService, or with err when it isn't nil.
func connectClient(t *testing.T, err error) *connect.Client {
	t.Helper()
	server := connect.NewServer()
	server.Register(connect.Method{
		Spec: connect.Spec{
			StreamType: connect.StreamTypeUnary,
			Schema:     booksv1.File_bookservice_v1_service_proto.Services().ByName("BookService").Methods().ByName("SearchBooks"),
			Procedure:  "/bookservice.v1.BookService/SearchBooks",
		},
		Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
			var in booksv1.SearchBooksRequest
			if rerr := stream.Receive(&in); rerr != nil {
				return rerr
			}
			if err != nil {
				return err
			}
			resp, serr := bookService{}.SearchBooks(ctx, &in)
			if serr != nil {
				return serr
			}
			return stream.Send(resp)
		},
	})
	return connect.NewClient(connectinprocess.New(server))
}

// TestForwardToConnect checks the connect variant against a connect-go v2 server in-process. A
// connect error gets the same structured result as a gRPC status.
func TestForwardToConnect(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, booksv1.ForwardBookServiceToConnect(srv, connectClient(t, nil)))
	result, err := srv.tool("books_search").Handler(context.Background(), json.RawMessage(`{"genre":"programming"}`))
	require.NoError(t, err)
	assert.Equal(t, "Found 2 books matching query", result.Content[0].Text)

	srv = &recorder{}
	require.NoError(t, booksv1.ForwardBookServiceToConnect(srv, connectClient(t, connect.NewError(connect.CodeNotFound, "missing"))))
	result, err = srv.tool("books_search").Handler(context.Background(), nil)
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Equal(t, "missing", result.Content[0].Text)
	assert.Equal(t, map[string]any{"code": "NotFound", "message": "missing"}, result.StructuredContent)
}
