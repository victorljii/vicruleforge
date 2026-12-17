package rule_test

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

var meta = rule.Meta{ID: "t", Language: "go", Severity: "warning", Message: "m"}

func withID(id string) rule.Meta {
	m := meta
	m.ID = id
	return m
}

func withSeverity(s string) rule.Meta {
	m := meta
	m.Severity = s
	return m
}

func TestAssemble(t *testing.T) {
	body := "rule:\n  kind: defer_statement\nconstraints:\n  A:\n    regex: ^x$\n"
	out, err := rule.Assemble(meta, body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "id: t\nlanguage: go\nseverity: warning\nmessage: m\nrule:\n") {
		t.Fatalf("输出：\n%s", out)
	}
	var m map[string]any
	if err := yaml.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["rule"].(map[string]any)["kind"] != "defer_statement" {
		t.Fatalf("rule 丢失：%v", m)
	}
}

func TestAssembleProblems(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	tests := []struct {
		name string
		meta rule.Meta
		body string
		want string
	}{
		{"禁止 fix", meta, "rule:\n  kind: x\nfix: y\n", "不允许使用 fix"},
		{"未知字段", meta, "rule:\n  kind: x\nfoo: 1\n", "出现了 foo"},
		{"缺少 rule", meta, "constraints: {}\n", "缺少 rule"},
		{"rule 不是映射", meta, "rule: x\n", "rule 必须是一个映射"},
		{"YAML 不合法", meta, "rule: [\n", "不是合法 YAML"},
		{"空主体", meta, "", "必须是一个 YAML 映射"},
		{"ID 不合法", withID("Bad ID"), "rule:\n  kind: x\n", "规则 ID"},
		{"级别不合法", withSeverity("fatal"), "rule:\n  kind: x\n", "severity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rule.Assemble(tt.meta, tt.body)
			var p rule.Problems
			if !errors.As(err, &p) || !strings.Contains(zh.Error(p), tt.want) {
				t.Fatalf("err = %v，应包含 %q", err, tt.want)
			}
		})
	}
}

func TestMultipleProblems(t *testing.T) {
	m := meta
	m.Language = ""
	_, err := rule.Assemble(m, "fix: x\n")
	var p rule.Problems
	if !errors.As(err, &p) || len(p) != 3 || err.Error() != "missing language; fix is not allowed in v0.1; missing rule" {
		t.Fatalf("err = %v", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); got != "缺少 language；v0.1 不允许使用 fix；缺少 rule" {
		t.Fatalf("Chinese diagnostic = %q", got)
	}
}

func TestProblemParameters(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	p := withID("ID\x00缺少 rule\n").Validate()
	if len(p) != 1 || !strings.Contains(zh.Error(p[0]), `规则 ID "ID\x00缺少 rule\n"`) ||
		!strings.Contains(p.Error(), `rule ID "ID\x00缺少 rule\n"`) {
		t.Fatalf("bad parameter: %v", p)
	}
	cause := errors.New("external message")
	if issues := (rule.Problems{cause}); !errors.Is(issues, cause) || zh.Error(issues) != cause.Error() {
		t.Fatalf("external message = %q", zh.Error(issues))
	}
}

func TestMarshalTests(t *testing.T) {
	tf := rule.TestFile{
		ID:      "t",
		Valid:   []string{"package p\n\nfunc f() {}\n"},
		Invalid: []string{"package p\n\nfunc g() {\n\tdefer x()\n}\n"},
	}
	out, err := rule.MarshalTests(tf)
	if err != nil {
		t.Fatal(err)
	}
	var back rule.TestFile
	if err := yaml.Unmarshal([]byte(out), &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != tf.ID || back.Valid[0] != tf.Valid[0] || back.Invalid[0] != tf.Invalid[0] {
		t.Fatalf("往返不一致：\n%s", out)
	}
}
