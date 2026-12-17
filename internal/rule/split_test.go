package rule_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

func TestSplitRoundTrip(t *testing.T) {
	body := "rule:\n  matches: call\nutils:\n  call:\n    pattern: f($A)\nconstraints:\n  A:\n    regex: ^x$\n"
	m := meta
	m.Message = "第一行：\n第二行\n"
	src, err := rule.Assemble(m, body)
	if err != nil {
		t.Fatal(err)
	}
	got, gotBody, err := rule.Split(src)
	if err != nil || got != m || gotBody != body {
		t.Fatalf("meta = %+v, body = %q, err = %v", got, gotBody, err)
	}
}

func TestSplitRejectsInvalidRule(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	const header = "id: t\nlanguage: go\nseverity: warning\nmessage: m\n"
	for _, tt := range []struct{ src, want string }{
		{"rule: [\n", "YAML"},
		{"[]", "映射"},
		{header, "缺少 rule"},
		{header + "rule: x\n", "rule 必须是一个映射"},
		{header + "rule: {}\nrule: {}\n", "rule"},
		{header + "rule: {}\nmetadata: {}\n", "metadata"},
		{header + "rule: {}\n---\n", "文档"},
		{"rule: {}\n", "规则 ID"},
	} {
		_, _, err := rule.Split(tt.src)
		if err == nil || !strings.Contains(zh.Error(err), tt.want) {
			t.Errorf("Split(%q) err = %v, want %q", tt.src, err, tt.want)
		}
	}
}
