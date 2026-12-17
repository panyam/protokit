package runtime

import (
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

func TestWithOptionsFiltersByMethod(t *testing.T) {
	inner := &completingServer{}
	srv := WithOptions(inner, IncludeMethods("Get*", "books.v1.Admin.*"), ExcludeMethods("*Internal"))
	for _, m := range []string{"books.v1.Books.GetBook", "books.v1.Books.GetInternal", "books.v1.Books.ListBooks", "books.v1.Admin.Reindex", ""} {
		require.NoError(t, srv.AddTool(Tool{Name: "tool " + m, Method: m}))
	}
	var got []string
	for _, tool := range inner.tools {
		got = append(got, tool.Method)
	}
	// GetInternal matches an include but the exclude wins; a tool without a Method always registers.
	assert.Equal(t, []string{"books.v1.Books.GetBook", "books.v1.Admin.Reindex", ""}, got)

	cs, ok := srv.(CompletionServer)
	require.True(t, ok, "WithOptions must keep a CompletionServer's completion support")
	require.NoError(t, cs.AddCompletion(Completion{Method: "books.v1.Books.ListBooks"}))
	require.NoError(t, cs.AddCompletion(Completion{Method: "books.v1.Books.GetBook"}))
	assert.Len(t, inner.completions, 1)
}

func TestWithOptionsKeepsWhatTheServerIs(t *testing.T) {
	plain := &baseServer{}
	assert.Equal(t, Server(plain), WithOptions(plain))
	_, isCompletion := WithOptions(plain, ExcludeMethods("x")).(CompletionServer)
	assert.False(t, isCompletion)

	srv := WithOptions(plain, ExcludeMethods("Skip*"))
	require.NoError(t, srv.AddResource(Resource{Method: "a.B.SkipMe"}))
	require.NoError(t, srv.AddResourceTemplate(ResourceTemplate{Method: "a.B.SkipMe"}))
	require.NoError(t, srv.AddPrompt(Prompt{Name: "p", Method: "a.B.SkipMe"}))
	require.NoError(t, srv.AddPrompt(Prompt{Name: "q", Method: "a.B.KeepMe"}))
	assert.Len(t, plain.prompts, 1)
}
