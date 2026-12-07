// Package prompts 存放各阶段的 prompt 模板。
package prompts

import (
	"embed"
	"io/fs"
	"strings"
	"text/template"
)

//go:embed *.tmpl
var files embed.FS

var tmpl = template.Must(loadTemplates())

func loadTemplates() (*template.Template, error) {
	names, err := fs.Glob(files, "*.tmpl")
	if err != nil {
		return nil, err
	}
	t := template.New("")
	for _, name := range names {
		content, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		normalized := strings.ReplaceAll(string(content), "\r\n", "\n")
		if _, err := t.New(name).Parse(normalized); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func Render(name string, data any) (string, error) {
	var b strings.Builder
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		return "", err
	}
	return b.String(), nil
}
