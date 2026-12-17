package golang_test

import (
	"errors"
	"go/scanner"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
)

func TestNormalize(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"完整文件原样保留", "package q\n\nfunc f() {}", "package q\n\nfunc f() {}\n"},
		{"补 package 子句", "func f() {}", "package p\n\nfunc f() {}\n"},
		{
			"裸语句包进函数",
			"for {\n\tdefer x()\n}",
			"package p\n\nfunc _() {\nfor {\n\tdefer x()\n}\n}\n",
		},
		{"CRLF 转成 LF", "func f() {}\r\n", "package p\n\nfunc f() {}\n"},
	}
	g := golang.New()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := g.Normalize(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeKeepsNumericLiteralSpelling(t *testing.T) {
	got, err := golang.New().Normalize("x := 0XAB + 1E6")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "0XAB + 1E6") {
		t.Fatalf("数字字面量被改写：%q", got)
	}
}

func TestNormalizeErrors(t *testing.T) {
	g := golang.New()
	for _, in := range []string{"", "   \n"} {
		if _, err := g.Normalize(in); err == nil || err.Error() != "code snippet is empty" {
			t.Errorf("Normalize(%q): %v", in, err)
		}
	}
	_, err := g.Normalize("func f( {")
	var cause scanner.ErrorList
	if !errors.As(err, &cause) || err.Error() != "failed to parse the completed snippet: "+cause.Error() {
		t.Fatalf("invalid Go: %v", err)
	}
}

func TestNormalizeKeepsRawStringContents(t *testing.T) {
	got, err := golang.New().Normalize("x := `a\nb`\n_ = x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "`a\nb`") {
		t.Fatalf("原始字符串内容被改写：%q", got)
	}
}

func TestCheck(t *testing.T) {
	g := golang.New()
	if err := g.Check("package p\n\nfunc f() {}\n"); err != nil {
		t.Fatalf("合法代码报错：%v", err)
	}
	if err := g.Check("package p\n\nfunc f( {\n"); err == nil {
		t.Fatal("语法错误没有报出来")
	}
}

func TestPromptHintsMentionsConversionPitfall(t *testing.T) {
	if !strings.Contains(golang.New().PromptHints(), "type_conversion_expression") {
		t.Fatal("Go 提示里缺少类型转换歧义的说明")
	}
}
