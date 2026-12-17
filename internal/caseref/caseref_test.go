package caseref_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/caseref"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want caseref.Ref
	}{
		{"@a.go", caseref.Ref{Path: "a.go"}},
		{"  @a.go  ", caseref.Ref{Path: "a.go"}},
		{"@a.go#3", caseref.Ref{Path: "a.go", Start: 3, End: 3}},
		{"@a.go#3-5", caseref.Ref{Path: "a.go", Start: 3, End: 5}},
		{"@a.go#L3-L5", caseref.Ref{Path: "a.go", Start: 3, End: 5}},
		{`@sub\dir\a.go#2`, caseref.Ref{Path: "sub/dir/a.go", Start: 2, End: 2}},
		{`@"my dir/a.go"#2-4`, caseref.Ref{Path: "my dir/a.go", Start: 2, End: 4}},
		{`@"my dir/a.go"`, caseref.Ref{Path: "my dir/a.go"}},
	}
	for _, tt := range tests {
		got, err := caseref.Parse(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", tt.in, got, err, tt.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"a.go", "@", "@#3", "@a.go#0", "@a.go#5-3", "@a.go#x", "@a.go#3-", `@"a.go`, "@a.go\nmore"} {
		if _, err := caseref.Parse(in); err == nil {
			t.Errorf("Parse(%q) 应当报错", in)
		}
	}
}

func TestReferenceDiagnostics(t *testing.T) {
	_, err := caseref.Parse("@file.go#4-2")
	if err == nil || err.Error() != "start line 4 is greater than end line 2" {
		t.Fatalf("err = %v", err)
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		text string
		end  int
		want string
	}{
		{"a\n", 3, "示例.go has only 1 line; line 3 is out of range"},
		{"a\nb\n", 4, "示例.go has only 2 lines; lines 3-4 are out of range"},
	} {
		writeFile(t, dir, "示例.go", tc.text)
		_, err := caseref.Read(dir, caseref.Ref{Path: "示例.go", Start: 3, End: tc.end})
		if err == nil || err.Error() != tc.want {
			t.Errorf("err = %v, want %q", err, tc.want)
		}
	}
}

func TestIsRef(t *testing.T) {
	if !caseref.IsRef("  @a.go") || caseref.IsRef("fmt.Println()") || caseref.IsRef("") {
		t.Fatal("IsRef 判断错误")
	}
}

func TestString(t *testing.T) {
	tests := map[caseref.Ref]string{
		{Path: "a.go"}:                          "a.go",
		{Path: "a.go", Start: 3, End: 3}:        "a.go#3",
		{Path: "a.go", Start: 3, End: 5}:        "a.go#3-5",
		{Path: "my dir/a.go", Start: 1, End: 2}: `"my dir/a.go"#1-2`,
	}
	for r, want := range tests {
		if got := r.String(); got != want {
			t.Errorf("%+v.String() = %q, want %q", r, got, want)
		}
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "sub/a.go", "l1\r\nl2\r\nl3\r\nl4\r\n")
	tests := []struct {
		ref  caseref.Ref
		want string
	}{
		{caseref.Ref{Path: "sub/a.go"}, "l1\nl2\nl3\nl4\n"},
		{caseref.Ref{Path: "sub/a.go", Start: 2, End: 3}, "l2\nl3\n"},
		{caseref.Ref{Path: "sub/a.go", Start: 4, End: 4}, "l4\n"},
		{caseref.Ref{Path: filepath.Join(dir, "sub", "a.go"), Start: 1, End: 1}, "l1\n"},
	}
	for _, tt := range tests {
		got, err := caseref.Read(dir, tt.ref)
		if err != nil || got != tt.want {
			t.Errorf("Read(%+v) = %q, %v; want %q", tt.ref, got, err, tt.want)
		}
	}
}

func TestReadErrors(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	dir := t.TempDir()
	writeFile(t, dir, "a.go", "l1\nl2\n")
	writeFile(t, dir, "bin.go", "a\x00b")
	writeFile(t, dir, "big.go", strings.Repeat("x", caseref.MaxBytes+1))
	tests := []struct {
		ref  caseref.Ref
		want string
	}{
		{caseref.Ref{Path: "missing.go"}, "不存在"},
		{caseref.Ref{Path: "."}, "目录"},
		{caseref.Ref{Path: "a.go", Start: 2, End: 3}, "只有 2 行"},
		{caseref.Ref{Path: "bin.go"}, "文本"},
		{caseref.Ref{Path: "big.go"}, "256 KB"},
	}
	for _, tt := range tests {
		_, err := caseref.Read(dir, tt.ref)
		if err == nil || !strings.Contains(zh.Error(err), tt.want) {
			t.Errorf("Read(%+v) err = %v, want contains %q", tt.ref, err, tt.want)
		}
	}
}
