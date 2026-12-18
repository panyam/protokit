package generator

import (
	"embed"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var fileTpl = template.Must(
	template.New("file.go.tmpl").Funcs(template.FuncMap{
		"str":  strconv.Quote,
		"raw":  rawString,
		"join": strings.Join,
	}).ParseFS(templateFS, "templates/file.go.tmpl"),
)

// rawString returns s as a Go raw string literal, so generated JSON schemas stay readable. A
// backtick or a carriage return can't go in a raw string, so then s comes out quoted.
func rawString(s string) string {
	if strings.ContainsAny(s, "`\r") {
		return strconv.Quote(s)
	}
	return "`" + s + "`"
}
