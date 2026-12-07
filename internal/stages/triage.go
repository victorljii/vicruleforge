package stages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/prompts"
)

type TriageResult struct {
	Verdict     string   `json:"verdict"`
	Reason      string   `json:"reason"`
	Limitations []string `json:"limitations"`
	RuleID      string   `json:"rule_id"`
	Severity    string   `json:"severity"`
	Message     string   `json:"message"`
}

// Overrides 是用户在命令行上指定、优先于模型给出的元信息。
type Overrides struct {
	RuleID   string
	Severity string
}

type UnexpressibleError struct {
	Reason string
}

func (e *UnexpressibleError) Error() string {
	return "这条规范不能写成 AST 规则：" + e.Reason
}

func Triage(ctx context.Context, d *Deps, s *Session, o Overrides) error {
	prompt, err := prompts.Render("triage.tmpl", map[string]any{
		"Lang": d.Lang.ID(),
		"Spec": s.Spec,
		"Bad":  s.Codes(ExpectInvalid, OriginUser),
		"Good": s.Codes(ExpectValid, OriginUser),
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "triage",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "triage",
		Schema:     json.RawMessage(triageSchema),
	}
	var t TriageResult
	if err := callJSON(ctx, d.LLM, req, &t, func() error { return validateTriage(t) }); err != nil {
		return err
	}
	s.Triage = t
	if t.Verdict == "unexpressible" {
		return &UnexpressibleError{Reason: t.Reason}
	}
	s.Meta = rule.Meta{
		ID:       firstNonEmpty(o.RuleID, t.RuleID),
		Language: d.Lang.ID(),
		Severity: firstNonEmpty(o.Severity, t.Severity),
		Message:  t.Message,
	}
	if p := s.Meta.Validate(); len(p) > 0 {
		return fmt.Errorf("规则元信息不合法：%w", p)
	}
	return nil
}

func validateTriage(t TriageResult) error {
	switch t.Verdict {
	case "expressible", "partial":
	case "unexpressible":
		if strings.TrimSpace(t.Reason) == "" {
			return errors.New("reason 不能为空")
		}
		return nil
	default:
		return fmt.Errorf("verdict %q 不合法", t.Verdict)
	}
	var p []string
	if strings.TrimSpace(t.Reason) == "" {
		p = append(p, "reason 不能为空")
	}
	if !rule.ValidID(t.RuleID) {
		p = append(p, fmt.Sprintf("rule_id %q 只能包含小写字母、数字和连字符", t.RuleID))
	}
	if !rule.ValidSeverity(t.Severity) {
		p = append(p, fmt.Sprintf("severity %q 不合法", t.Severity))
	}
	if strings.TrimSpace(t.Message) == "" {
		p = append(p, "message 不能为空")
	}
	if len(p) > 0 {
		return errors.New(strings.Join(p, "；"))
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
