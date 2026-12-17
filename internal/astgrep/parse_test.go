package astgrep

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want [3]int
	}{
		{"ast-grep 0.51.3\n", [3]int{0, 51, 3}},
		{"ast-grep 1.2.3-beta.1", [3]int{1, 2, 3}},
	}
	for _, tt := range tests {
		got, err := ParseVersion(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("ParseVersion(%q) = %v, %v", tt.in, got, err)
		}
	}
	if _, err := ParseVersion("garbage\n"); err == nil || err.Error() != `unrecognized version output: "garbage\n"` {
		t.Errorf("invalid output: %v", err)
	}
}

const multiNodeStderr = "Debug AST:\r\n" +
	"source_file (0,0)-(1,30)\r\n" +
	"  package_clause (0,0)-(0,9)\r\n" +
	"    package_identifier (0,8)-(0,9)\r\n" +
	"  function_declaration (1,0)-(1,30)\r\n" +
	"\r\n" +
	"Error: Cannot parse query as a valid pattern.\r\n" +
	"Help: The pattern either fails to parse or contains error.\r\n"

func TestExtractDebugTree(t *testing.T) {
	tree, ok := ExtractDebugTree(multiNodeStderr)
	want := "source_file (0,0)-(1,30)\n" +
		"  package_clause (0,0)-(0,9)\n" +
		"    package_identifier (0,8)-(0,9)\n" +
		"  function_declaration (1,0)-(1,30)\n"
	if !ok || tree != want {
		t.Fatalf("got %q, %v", tree, ok)
	}
	if _, ok := ExtractDebugTree("Error: something else\n"); ok {
		t.Fatal("没有 Debug AST 头时应当返回 false")
	}
}

const streamLine = `{"text":"defer x()","range":{"byteOffset":{"start":39,"end":48},` +
	`"start":{"line":1,"column":26},"end":{"line":1,"column":35}},"file":"cases\\valid_1.go",` +
	`"lines":"func f() { for { func() { defer x() }() } }\r","language":"Go",` +
	`"ruleId":"no-defer-in-loop","severity":"warning","note":null,"message":"m"}`

func TestParseStream(t *testing.T) {
	ms, err := ParseStream(strings.NewReader(streamLine + "\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Match{
		File: `cases\valid_1.go`, Text: "defer x()", RuleID: "no-defer-in-loop",
		Line: 1, Column: 26, StartByte: 39, EndByte: 48,
	}
	if len(ms) != 1 || ms[0] != want {
		t.Fatalf("got %+v", ms)
	}
	_, err = ParseStream(strings.NewReader("not json\n"))
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) || err.Error() != "failed to parse ast-grep output: "+syntax.Error() {
		t.Fatalf("invalid stream: %v", err)
	}
}

const badKindStderr = "Error: Cannot parse rule badkind.yml\n" +
	"Help: The file is not a valid ast-grep rule. Please refer to doc and fix the error.\n" +
	"✖ Caused by\n" +
	"╰▻ Fail to parse yaml as Rule.\n" +
	"╰▻ Kind `for_stmt` is invalid.\n"

func TestRuleErrorDetail(t *testing.T) {
	got := ruleErrorDetail(badKindStderr)
	if got != "Fail to parse yaml as Rule. / Kind `for_stmt` is invalid." {
		t.Fatalf("got %q", got)
	}
}

func TestLocalizedToolErrors(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	exec := Exec{ExitCode: 4, Stderr: "  raw 错误 {{.Code}}\n"}
	for _, tt := range []struct {
		err error
		en  string
		zh  string
	}{
		{&ToolError{Op: "扫描", Exec: exec}, "scan: ast-grep exited with code 4: raw 错误 {{.Code}}", "扫描：ast-grep 退出码 4：raw 错误 {{.Code}}"},
		{&ToolError{Op: "导出语法树", Exec: exec}, "dump syntax tree: ast-grep exited with code 4: raw 错误 {{.Code}}", "导出语法树：ast-grep 退出码 4：raw 错误 {{.Code}}"},
		{&ToolError{Op: "custom", Exec: exec}, "custom: ast-grep exited with code 4: raw 错误 {{.Code}}", "custom：ast-grep 退出码 4：raw 错误 {{.Code}}"},
		{&RuleError{Message: "bad 节点"}, "ast-grep rejected the rule: bad 节点", "ast-grep 拒绝了这条规则：bad 节点"},
	} {
		if got := tt.err.Error(); got != tt.en {
			t.Errorf("Error() = %q, want %q", got, tt.en)
		}
		if got := zh.Error(tt.err); got != tt.zh {
			t.Errorf("zh-CN = %q, want %q", got, tt.zh)
		}
	}
}
