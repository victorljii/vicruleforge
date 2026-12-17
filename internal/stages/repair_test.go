package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func TestRepairUsesFailingCasesOnly(t *testing.T) {
	out := `{"rule_body_yaml":"rule:\n  kind: go_statement\n","rationale":"改了 kind"}`
	sc := llm.NewScripted().Add("repair", out)
	ag := &fakeAstGrep{tree: "TREE-OF-VALID\n"}
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: ag}
	s := newSession(t, "rule:\n  kind: defer_statement\n")
	s.Cases[1].Code = "package p\n\nfunc ok() {}\n"
	s.Attempts = []stages.Attempt{{
		RuleBody: s.RuleBody,
		Failures: []stages.Failure{{Case: "user-valid-1", Kind: stages.Noisy, Hits: 2}},
	}}
	casesBefore := len(s.Cases)

	if err := stages.Repair(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if s.RuleBody != "rule:\n  kind: go_statement\n" || len(s.Cases) != casesBefore {
		t.Fatalf("body = %q, cases = %d", s.RuleBody, len(s.Cases))
	}
	prompt := sc.Requests[0].Messages[0].Content
	wants := []string{
		"MUST NOT report this code but reported it 2 time(s)", "func ok() {}", "TREE-OF-VALID",
	}
	for _, want := range wants {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q：\n%s", want, prompt)
		}
	}
	if len(ag.dumped) != 1 {
		t.Fatalf("应当只为失败用例导出语法树，实际 %d 次", len(ag.dumped))
	}
}

func TestRepairIncludesProblems(t *testing.T) {
	out := `{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":"r"}`
	sc := llm.NewScripted().Add("repair", out)
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := newSession(t, "fix: x\n")
	s.Attempts = []stages.Attempt{{RuleBody: s.RuleBody, Problems: []string{"v0.1 不允许使用 fix"}}}
	if err := stages.Repair(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sc.Requests[0].Messages[0].Content, "v0.1 不允许使用 fix") {
		t.Fatal("prompt 缺少拒绝原因")
	}
}

func TestRepairKeepsLastTestedFailuresAcrossRejectedRules(t *testing.T) {
	const out = `{"rule_body_yaml":"rule:\n  kind: go_statement\n","rationale":"r"}`
	sc := llm.NewScripted().Add("repair", out, out)
	ag := &fakeAstGrep{tree: "FAILURE-AST\n"}
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: ag}
	s := newSession(t, "rule:\n  has: {}\n  has: {}\n")
	s.Cases[0].Code = "func missed() {}"
	s.Cases[1].Code = "func allowed() {}"
	s.Attempts = []stages.Attempt{
		{Problems: []string{"obsolete error"}},
		{Failures: []stages.Failure{{Case: "user-invalid-1", Kind: stages.Missing}}},
		{Problems: []string{"invalid kind"}},
		{Problems: []string{"bad pattern"}},
		{RuleBody: s.RuleBody, Problems: []string{"duplicate mapping key: has"}},
	}
	if err := stages.Repair(t.Context(), d, s); err != nil {
		t.Fatal(err)
	}
	prompt := sc.Requests[0].Messages[0].Content
	for _, want := range []string{"duplicate mapping key: has", "invalid kind", "last tested", "func missed() {}\n```", "FAILURE-AST", "stopBy: end", "has", "inside", "all"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("纠错提示缺少 %q", want)
		}
	}
	if strings.Contains(prompt, "obsolete error") || strings.Contains(prompt, "func allowed") || len(ag.dumped) != 1 {
		t.Fatalf("不应带入过期错误或通过用例：%s", prompt)
	}
	s.Attempts = append(s.Attempts, stages.Attempt{RuleBody: s.RuleBody,
		Failures: []stages.Failure{{Case: "user-valid-1", Kind: stages.Noisy, Hits: 1}}})
	if err := stages.Repair(t.Context(), d, s); err != nil {
		t.Fatal(err)
	}
	prompt = sc.Requests[1].Messages[0].Content
	if strings.Contains(prompt, "func missed") || !strings.Contains(prompt, "func allowed") {
		t.Fatalf("重新验证后应只展示当前失败的源码：%s", prompt)
	}
}

func TestRepairRequiresFailedAttempt(t *testing.T) {
	d := &stages.Deps{LLM: llm.NewScripted(), Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := newSession(t, "rule:\n  kind: x\n")
	if err := stages.Repair(context.Background(), d, s); err == nil {
		t.Fatal("没有失败记录时应当报错")
	}
	s.Attempts = []stages.Attempt{{RuleBody: s.RuleBody}}
	if err := stages.Repair(context.Background(), d, s); err == nil {
		t.Fatal("最近一次已通过时应当报错")
	}
}
