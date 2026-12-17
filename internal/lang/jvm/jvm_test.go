package jvm_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/lang/jvm"
)

func TestNormalize(t *testing.T) {
	ag := astgreptest.Runner(t)
	dump := func(id, code string) (string, error) { return ag.DumpCST(t.Context(), id, code) }
	java, kotlin := jvm.NewJava(dump), jvm.NewKotlin(dump)
	for _, tt := range []struct {
		l       lang.Language
		snippet string
		wrapper string
	}{
		{java, "package demo;\r\nclass Demo { void run() { work(); } }", ""},
		{java, "@Override\npublic void run() { work(); }", "class "},
		{java, "--i;", "void "},
		{java, "final int i = 0;", "void "},
		{java, "for (User u : users) { repo.save(u); }", "void "},
		{java, "repo.save(x); // keep this comment", "void "},
		{kotlin, "package demo\nfun String.log() = println(this)", ""},
		{kotlin, "@Test\nfun demo() = println(1)", ""},
		{kotlin, "val message = \"hello $name\"", ""},
		{kotlin, "--i", "fun "},
		{kotlin, "items.forEach { println(it) }", "fun "},
		{kotlin, "for (item in items) { repo.save(item) }", "fun "},
	} {
		t.Run(tt.l.ID()+"/"+tt.snippet, func(t *testing.T) {
			got, err := tt.l.Normalize(tt.snippet)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.ReplaceAll(tt.snippet, "\r\n", "\n") + "\n"
			if !strings.Contains(got, want) || !strings.Contains(got, tt.wrapper) || (tt.wrapper == "" && got != want) {
				t.Errorf("补全结果：%q", got)
			}
			if again, err := tt.l.Normalize(got); err != nil || again != got {
				t.Errorf("重复补全：%q, %v", again, err)
			}
		})
	}
	for _, tt := range []struct {
		l   lang.Language
		src string
	}{
		{java, " "}, {java, "class Demo { void run() { foo(); }"},
		{java, "for (int i = 0;"}, {kotlin, "fun broken( {"}, {kotlin, "if (x) {"},
	} {
		if _, err := tt.l.Normalize(tt.src); err == nil {
			t.Errorf("%s 接受了残缺代码 %q", tt.l.ID(), tt.src)
		}
		if err := tt.l.Check(tt.src); err == nil {
			t.Errorf("%s Check 未报错：%q", tt.l.ID(), tt.src)
		}
	}
}

func TestNormalizeSyntaxError(t *testing.T) {
	java := jvm.NewJava(func(id, src string) (string, error) {
		if src == "work();\n" {
			return "program\n  expression_statement (0,0)-(0,7)\n", nil
		}
		return "program\n  MISSING } (1,0)-(1,0)\n", nil
	})
	_, err := java.Normalize("work();")
	if err == nil || err.Error() != "failed to parse the completed snippet: java syntax error: MISSING } (1,0)-(1,0)" {
		t.Fatalf("err = %v", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); got != "补全后仍无法解析：java 语法错误：MISSING } (1,0)-(1,0)" {
		t.Fatalf("zh-CN = %q", got)
	}
}

func TestJavaFieldWithModifiers(t *testing.T) {
	ag := astgreptest.Runner(t)
	java := jvm.NewJava(func(id, src string) (string, error) { return ag.DumpCST(t.Context(), id, src) })
	for _, src := range []string{"@Autowired private Service service;", "static final int LIMIT = 10;"} {
		got, err := java.Normalize(src)
		if err != nil {
			t.Fatal(err)
		}
		tree, err := ag.DumpAST(t.Context(), java.ID(), got)
		if err != nil || !strings.Contains(tree, "field_declaration") {
			t.Errorf("字段被错误包装：%s\n%s\n%v", got, tree, err)
		}
	}
}
