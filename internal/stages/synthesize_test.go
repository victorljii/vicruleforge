package stages_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const synthOut = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":"r",` +
	`"extra_cases":[{"expect":"invalid","code":"for {\n\tdefer x()\n}"},` +
	`{"expect":"valid","code":"x()"},{"expect":"valid","code":"func f( {"}]}`

func TestSynthesize(t *testing.T) {
	sc := llm.NewScripted().Add("synthesize", synthOut)
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := triageSession()
	s.Cases[0].AST = "source_file (0,0)-(2,12)\n"
	s.Triage = stages.TriageResult{Verdict: "partial", Reason: "r", Limitations: []string{"看不到类型"}}
	zh, _ := i18n.Match("zh-CN")
	if err := stages.Synthesize(i18n.With(t.Context(), zh), d, s); err != nil {
		t.Fatal(err)
	}
	if s.RuleBody != "rule:\n  kind: defer_statement\n" || s.Rationale != "r" {
		t.Fatalf("body = %q", s.RuleBody)
	}
	var names []string
	for _, c := range s.Cases {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "user-invalid-1,model-invalid-1,model-valid-1" {
		t.Fatalf("names = %s", got)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "第 3 条") {
		t.Fatalf("warnings = %v", s.Warnings)
	}
	prompt := sc.Requests[0].Messages[0].Content
	wants := []string{
		"MUST report", "source_file (0,0)-(2,12)", "看不到类型", "type_conversion_expression",
	}
	for _, want := range wants {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q", want)
		}
	}
}
