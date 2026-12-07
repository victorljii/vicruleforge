package prompts_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/prompts"
)

func TestRenderTriage(t *testing.T) {
	out, err := prompts.Render("triage.tmpl", map[string]any{
		"Lang": "go", "Spec": "禁止 X", "Bad": []string{"package p\n"}, "Good": []string(nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"禁止 X", "Violating example:", "```go\npackage p\n```"} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q：\n%s", want, out)
		}
	}
	if strings.Contains(out, "Compliant example:") {
		t.Error("没有合规示例时不应出现 Compliant example")
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, err := prompts.Render("nope.tmpl", nil); err == nil {
		t.Fatal("不存在的模板应当报错")
	}
}

func TestRenderedTemplatesUseLF(t *testing.T) {
	data := map[string]any{
		"Lang": "go", "Spec": "x", "Bad": []string{}, "Good": []string{},
		"Triage": map[string]any{
			"Verdict": "expressible", "Reason": "r", "Limitations": []string{},
		},
		"Hints": "", "Cases": []any{}, "RuleBody": "", "Problems": []string{}, "Failing": []any{},
	}
	for _, name := range []string{"triage.tmpl", "synthesize.tmpl", "repair.tmpl"} {
		t.Run(name, func(t *testing.T) {
			out, err := prompts.Render(name, data)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "\r") {
				t.Fatalf("%s 含有 CR 字符", name)
			}
		})
	}
}
