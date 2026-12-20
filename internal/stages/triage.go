package stages

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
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

func (e *UnexpressibleError) Error() string { return e.Localize(i18n.Locale{}) }

func (e *UnexpressibleError) Localize(l i18n.Locale) string {
	return l.T("stages.unexpressible", i18n.Data{"Reason": e.Reason})
}

func Triage(ctx context.Context, d *Deps, s *Session, o Overrides) error {
	prompt, err := prompts.Render("triage.tmpl", map[string]any{
		"Locale":  i18n.From(ctx).Tag(),
		"Lang":    d.Lang.ID(),
		"Spec":    s.Spec,
		"Purpose": strings.TrimSpace(s.Purpose),
		"Bad":     s.Codes(ExpectInvalid, OriginUser),
		"Good":    s.Codes(ExpectValid, OriginUser),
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
		return i18n.Wrap(p, "stages.invalid_meta")
	}
	return nil
}

type triageProblems []error

func (p triageProblems) Error() string { return p.Localize(i18n.Locale{}) }

func (p triageProblems) Localize(l i18n.Locale) string {
	messages := make([]string, len(p))
	for i, err := range p {
		messages[i] = l.Error(err)
	}
	return strings.Join(messages, l.T("stages.problem_separator"))
}

func validateTriage(t TriageResult) error {
	switch t.Verdict {
	case "expressible", "partial":
	case "unexpressible":
		if strings.TrimSpace(t.Reason) == "" {
			return i18n.NewError("stages.empty_reason")
		}
		return nil
	default:
		return i18n.NewError("stages.invalid_verdict", i18n.Data{"Verdict": t.Verdict})
	}
	var p triageProblems
	if strings.TrimSpace(t.Reason) == "" {
		p = append(p, i18n.NewError("stages.empty_reason"))
	}
	if !rule.ValidID(t.RuleID) {
		p = append(p, i18n.NewError("stages.invalid_rule_id", i18n.Data{"ID": t.RuleID}))
	}
	if !rule.ValidSeverity(t.Severity) {
		p = append(p, i18n.NewError("stages.invalid_severity", i18n.Data{"Severity": t.Severity}))
	}
	if strings.TrimSpace(t.Message) == "" {
		p = append(p, i18n.NewError("stages.empty_message"))
	}
	if len(p) > 0 {
		return p
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
