package stages

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

type repairOutput struct {
	RuleBodyYAML string `json:"rule_body_yaml"`
	Rationale    string `json:"rationale"`
}

// 被拒绝的规则没有执行用例，不能用空的 Failures 覆盖最近一次实际扫描的结果。
func lastTestedFailures(attempts []Attempt) []Failure {
	for i := len(attempts) - 1; i >= 0; i-- {
		if len(attempts[i].Problems) == 0 {
			return attempts[i].Failures
		}
	}
	return nil
}

// 仅概括此前的校验结果，避免反复发送完整规则和语法树。
func repairHistory(previous []Attempt) []string {
	var history []string
	for i := max(0, len(previous)-3); i < len(previous); i++ {
		a := &previous[i]
		if len(a.Problems) != 0 {
			history = append(history, fmt.Sprintf("Check %d rejected: %.240s", i+1, a.Problems[0]))
			continue
		}
		var details []string
		for _, f := range a.Failures[:min(5, len(a.Failures))] {
			details = append(details, string(f.Kind)+" "+f.Case)
		}
		history = append(history, fmt.Sprintf("Check %d: %d failures (%s)", i+1, len(a.Failures), strings.Join(details, ", ")))
	}
	return history
}

// Repair 根据当前规则与最近一次实际扫描的失败用例修改规则主体。用例集保持不变。
func Repair(ctx context.Context, d *Deps, s *Session) error {
	a := s.LastAttempt()
	if a == nil || a.Passed() {
		return i18n.NewError("stages.repair_requires_failure")
	}
	var failing []caseView
	for _, f := range lastTestedFailures(s.Attempts) {
		c := s.Case(f.Case)
		if err := ensureAST(ctx, d, c); err != nil {
			return err
		}
		v := viewOf(c)
		// 只为提示中的 Markdown 结束标记补换行，不修改冻结的源码。
		if !strings.HasSuffix(v.Code, "\n") {
			v.Code += "\n"
		}
		v.Hits = f.Hits
		failing = append(failing, v)
	}
	prompt, err := prompts.Render("repair.tmpl", map[string]any{
		"Locale": i18n.From(ctx).Tag(),
		"Lang":   d.Lang.ID(), "Hints": d.Lang.PromptHints(),
		"Spec": s.Spec, "Purpose": strings.TrimSpace(s.Purpose),
		"RuleBody": strings.TrimRight(a.RuleBody, "\n"), "Problems": a.Problems, "Failing": failing,
		"History": repairHistory(s.Attempts[:len(s.Attempts)-1]), "RepairHint": s.RepairHint,
		"Rationale": s.Rationale,
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "repair",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "repair",
		Schema:     json.RawMessage(repairSchema),
	}
	var out repairOutput
	validate := func() error {
		if strings.TrimSpace(out.RuleBodyYAML) == "" {
			return i18n.NewError("stages.empty_rule_body")
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return err
	}
	s.RuleBody, s.Rationale = out.RuleBodyYAML, out.Rationale
	return nil
}
