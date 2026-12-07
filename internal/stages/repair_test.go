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
