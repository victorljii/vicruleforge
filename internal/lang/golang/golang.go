// Package golang 是 Go 语言插件。
package golang

import (
	_ "embed"
	"go/parser"
	"go/token"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

//go:embed hints.md
var hints string

type Go struct{}

func New() Go { return Go{} }

func (Go) ID() string { return "go" }

func (Go) Extensions() []string { return []string{".go"} }

func (Go) PromptHints() string { return hints }

func (Go) Check(src string) error {
	mode := parser.AllErrors | parser.SkipObjectResolution
	_, err := parser.ParseFile(token.NewFileSet(), "snippet.go", src, mode)
	return err
}

// Normalize 依次尝试：原样、补 package 子句、再包进函数体，返回第一个能解析的版本。
func (g Go) Normalize(snippet string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(snippet, "\r\n", "\n"))
	if s == "" {
		return "", i18n.NewError("lang.empty_snippet")
	}
	candidates := []string{
		s + "\n",
		"package p\n\n" + s + "\n",
		"package p\n\nfunc _() {\n" + s + "\n}\n",
	}
	var err error
	for _, c := range candidates {
		if err = g.Check(c); err == nil {
			return c, nil
		}
	}
	return "", i18n.Wrap(err, "lang.parse_completed")
}
