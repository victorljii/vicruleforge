package stages

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

type repairOutput struct {
	RuleBodyYAML string `json:"rule_body_yaml"`
	Rationale    string `json:"rationale"`
}

// Repair 根据最近一次失败的校验结果修改规则主体。用例集保持不变。
func Repair(ctx context.Context, d *Deps, s *Session) error {
	a := s.LastAttempt()
	if a == nil || a.Passed() {
		return errors.New("Repair 需要一次失败的校验结果")
	}
	var failing []caseView
	for _, f := range a.Failures {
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
		"Lang": d.Lang.ID(), "Spec": s.Spec, "Hints": d.Lang.PromptHints(),
		"RuleBody": strings.TrimRight(a.RuleBody, "\n"), "Problems": a.Problems, "Failing": failing,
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
			return errors.New("rule_body_yaml 不能为空")
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return err
	}
	s.RuleBody, s.Rationale = out.RuleBodyYAML, out.Rationale
	return nil
}
