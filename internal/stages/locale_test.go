package stages_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func TestModelContextAndOutputLanguages(t *testing.T) {
	for _, tc := range []struct {
		requested, tag, spec, purpose, message, explanation, warning string
	}{
		{"", "en", "禁止 defer", "", "请勿使用 defer", "Matches defer", "Discarded"},
		{"zh", "zh-CN", "No defer\n\n## Additional specification\n\n- Except in tests", "避免延迟释放资源", "Do not use defer", "匹配 defer", "丢弃"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()
			l, ok := i18n.Match(tc.requested)
			if !ok {
				t.Fatalf("unsupported locale %q", tc.requested)
			}
			ctx := i18n.With(t.Context(), l)
			sc := llm.NewScripted().
				Add("triage", fmt.Sprintf(`{"verdict":"partial","reason":%q,"limitations":[%q],"rule_id":"no-defer","severity":"error","message":%q}`, tc.explanation, tc.explanation, tc.message)).
				Add("synthesize", synthOut).
				Add("repair", fmt.Sprintf(`{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":%q}`, tc.explanation)).
				Add("suggest", fmt.Sprintf(`{"cases":[{"title":%q,"code":"defer x()"},{"title":"Broken","code":"func f( {"}]}`, tc.explanation))
			d := &stages.Deps{Lang: golang.New(), LLM: sc, AstGrep: &fakeAstGrep{}}
			s := &stages.Session{Spec: tc.spec, Purpose: tc.purpose}
			if err := stages.Triage(ctx, d, s, stages.Overrides{}); err != nil {
				t.Fatal(err)
			}
			if err := stages.Synthesize(ctx, d, s); err != nil {
				t.Fatal(err)
			}
			if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], tc.warning) {
				t.Errorf("synthesis warnings = %v", s.Warnings)
			}
			s.Attempts = []stages.Attempt{{RuleBody: s.RuleBody, Problems: []string{"bad pattern"}}}
			if err := stages.Repair(ctx, d, s); err != nil {
				t.Fatal(err)
			}
			yml, err := rule.Assemble(s.Meta, s.RuleBody)
			if err != nil {
				t.Fatal(err)
			}
			meta, _, err := rule.Split(yml)
			if err != nil || meta.Message != tc.message || s.Triage.Message != tc.message ||
				s.Triage.Reason != tc.explanation || s.Rationale != tc.explanation {
				t.Fatalf("triage = %+v, rationale = %q, rule = %s, err = %v", s.Triage, s.Rationale, yml, err)
			}
			got, warnings, err := stages.Suggest(ctx, d, stages.SuggestInput{
				Spec: tc.spec, Purpose: tc.purpose, Expect: stages.ExpectInvalid, Count: 2,
			})
			if err != nil || len(got) != 1 || got[0].Title != tc.explanation || len(warnings) != 1 ||
				!strings.Contains(warnings[0], tc.warning) || !strings.Contains(warnings[0], "Broken") {
				t.Errorf("suggestions = %+v, warnings = %v, err = %v", got, warnings, err)
			}
			if len(sc.Requests) != 4 {
				t.Fatalf("requests = %d, want 4", len(sc.Requests))
			}
			fields := map[string][]string{
				"triage": {"reason", "limitations"}, "synthesize": {"rationale"},
				"repair": {"rationale"}, "suggest": {"title"},
			}
			for _, req := range sc.Requests {
				prompt := req.Messages[0].Content
				checkConventionPrompt(t, req.Stage, prompt, tc.spec, tc.purpose)
				checkPromptLanguage(t, req.Stage, prompt, tc.tag, fields[req.Stage])
			}
		})
	}
}

func checkConventionPrompt(t *testing.T, stage, prompt, spec, purpose string) {
	t.Helper()
	if !strings.Contains(prompt, "<convention>\n"+spec+"\n</convention>") {
		t.Errorf("%s lost convention %q", stage, spec)
	}
	const scope = "Use the purpose only as background. The convention defines the scope."
	if purpose == "" {
		if strings.Contains(prompt, "<purpose>") || strings.Contains(prompt, "</purpose>") || strings.Contains(prompt, scope) {
			t.Errorf("%s: unexpected purpose context", stage)
		}
		return
	}
	if !strings.Contains(prompt, scope+"\n<purpose>\n"+purpose+"\n</purpose>") || strings.Count(prompt, purpose) != 1 {
		t.Errorf("%s: expected purpose once as separate background: %s", stage, prompt)
	}
}

func checkPromptLanguage(t *testing.T, stage, prompt, tag string, fields []string) {
	t.Helper()
	for _, field := range fields {
		if !strings.Contains(prompt, field+": in "+tag+",") {
			t.Errorf("%s: missing %s language %s", stage, field, tag)
		}
	}
	if strings.Contains(prompt, "same language as the convention") != (stage == "triage") {
		t.Errorf("%s: only message should follow the convention language", stage)
	}
}

func TestLocalizedStageErrors(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	sc := llm.NewScripted().Add("triage", "bad", `{"verdict":"partial","rule_id":"Bad ID","severity":"unknown"}`)
	d := &stages.Deps{Lang: golang.New(), LLM: sc}
	err := stages.Triage(i18n.With(t.Context(), zh), d, triageSession(), stages.Overrides{})
	if err == nil || !strings.Contains(err.Error(), "Invalid model output") {
		t.Fatalf("default error = %v", err)
	}
	for _, want := range []string{"triage 阶段模型输出不合格", "reason 不能为空", "Bad ID", "unknown", "message 不能为空"} {
		if !strings.Contains(zh.Error(err), want) {
			t.Errorf("missing %q in %q", want, zh.Error(err))
		}
	}
	unexpressible := &stages.UnexpressibleError{Reason: "needs types"}
	if !strings.Contains(unexpressible.Error(), "AST rule") || !strings.Contains(zh.Error(unexpressible), "不能写成 AST 规则：needs types") {
		t.Fatalf("en = %q, zh = %q", unexpressible.Error(), zh.Error(unexpressible))
	}
}
