package generator

import (
	"embed"
	"strconv"
	"text/template"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var fileTpl = template.Must(
	template.New("file.go.tmpl").Funcs(template.FuncMap{
		"str": strconv.Quote,
	}).ParseFS(templateFS, "templates/file.go.tmpl"),
)
