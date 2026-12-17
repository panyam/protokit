package generator

import (
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
)

// TestURITemplateVars covers the cases mcpkit's core.URITemplateVars handled through
// yosida95/uritemplate, which this replaces.
func TestURITemplateVars(t *testing.T) {
	cases := []struct {
		uri  string
		want []string
	}{
		{"config://app/settings", nil},
		{"book://{book_id}", []string{"book_id"}},
		{"author://{author_id}/books", []string{"author_id"}},
		{"file:///{+path}", []string{"path"}},
		{"search://{?q,page}", []string{"q", "page"}},
		{"x://{a}/{b}/{a}", []string{"a", "b"}},
		{"x://{list*}/{name:3}", []string{"list", "name"}},
		{"x://{pos.q}", []string{"pos.q"}},
		{"x://{%41b}", []string{"%41b"}},
		{"x://{unclosed", nil},
		{"x://}{a}", nil},
		{"x://{a{b}}", nil},
		{"x://{}", nil},
		{"x://{a-b}", nil},
		{"x://{.a}", []string{"a"}},
		{"x://{a.}", nil},
		{"x://{a..b}", nil},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, uriTemplateVars(c.uri), c.uri)
	}
}
