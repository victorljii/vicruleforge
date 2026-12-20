package stages

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

const maxExtraCases = 8

type caseView struct {
	Name    string
	Invalid bool
	Code    string
	AST     string
	Hits    int
}

func viewOf(c *Case) caseView {
	return caseView{Name: c.Name, Invalid: c.Expect == ExpectInvalid, Code: c.Code, AST: c.AST}
}

type extraCase struct {
	Expect Expect `json:"expect"`
	Code   string `json:"code"`
}

type synthesizeOutput struct {
	RuleBodyYAML string      `json:"rule_body_yaml"`
	Rationale    string      `json:"rationale"`
	ExtraCases   []extraCase `json:"extra_cases"`
}

// Synthesize 生成第一版规则主体，并把模型补充的用例补全后加入用例集。
func Synthesize(ctx context.Context, d *Deps, s *Session) error {
	var views []caseView
	for _, c := range s.Cases {
		if c.Origin == OriginUser {
			views = append(views, viewOf(c))
		}
	}
	l := i18n.From(ctx)
	prompt, err := prompts.Render("synthesize.tmpl", map[string]any{
		"Locale": l.Tag(),
		"Lang":   d.Lang.ID(), "Triage": s.Triage,
		"Spec": s.Spec, "Purpose": strings.TrimSpace(s.Purpose),
		"Hints": d.Lang.PromptHints(), "Cases": views,
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "synthesize",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "synthesize",
		Schema:     json.RawMessage(synthesizeSchema),
	}
	var out synthesizeOutput
	validate := func() error {
		if strings.TrimSpace(out.RuleBodyYAML) == "" {
			return i18n.NewError("stages.empty_rule_body")
		}
		for i, c := range out.ExtraCases {
			if c.Expect != ExpectInvalid && c.Expect != ExpectValid {
				return i18n.NewError("stages.invalid_expect", i18n.Data{"Index": i, "Expect": c.Expect})
			}
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return err
	}
	s.RuleBody, s.Rationale = out.RuleBodyYAML, out.Rationale
	for i, ec := range out.ExtraCases {
		if i >= maxExtraCases {
			msg := l.T("stages.extra_limit", i18n.Data{"Count": len(out.ExtraCases), "Limit": maxExtraCases})
			s.Warnings = append(s.Warnings, msg)
			break
		}
		code, err := d.Lang.Normalize(ec.Code)
		if err != nil {
			s.Warnings = append(s.Warnings, l.T("stages.discard_extra", i18n.Data{"Index": i + 1, "Err": l.Error(err)}))
			continue
		}
		s.AddCase(OriginModel, ec.Expect, code)
	}
	return nil
}
