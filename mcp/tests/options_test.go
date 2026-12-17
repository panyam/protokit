package tests

import (
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	booksv1 "github.com/panyam/protokit/mcp/tests/gen/go/bookservice/v1"
)

// TestRegisterWithOptions drives registration options through generated code: each definition
// carries its rpc's full name, and a tool carries its request descriptor.
func TestRegisterWithOptions(t *testing.T) {
	srv := &completingRecorder{}
	impl := bookService{}
	require.NoError(t, booksv1.RegisterBookServiceMCP(srv, impl, runtime.ExcludeMethods("ReviewBook")))
	require.NoError(t, booksv1.RegisterBookServiceMCPResources(srv, impl, runtime.IncludeMethods("bookservice.v1.BookService.GetBook")))
	require.NoError(t, booksv1.RegisterBookServiceMCPPrompts(srv, impl, runtime.IncludeMethods("Summarize*")))
	require.NoError(t, booksv1.RegisterBookServiceMCPCompletions(srv, impl, runtime.ExcludeMethods("GetBook")))

	require.Len(t, srv.tools, 1)
	tool := srv.tools[0]
	assert.Equal(t, "books_search", tool.Name)
	assert.Equal(t, "bookservice.v1.BookService.SearchBooks", tool.Method)
	require.NotNil(t, tool.Input)
	assert.Equal(t, "bookservice.v1.SearchBooksRequest", string(tool.Input.FullName()))

	require.Len(t, srv.templates, 1)
	assert.Equal(t, "book://{book_id}", srv.templates[0].URITemplate)
	require.Len(t, srv.prompts, 1)
	assert.Equal(t, "books_summarize", srv.prompts[0].Name)
	// GetBook's completion goes with its template; the prompt's stays.
	require.Len(t, srv.completions, 1)
	assert.Equal(t, "bookservice.v1.BookService.SummarizeBook", srv.completions[0].Method)
}
