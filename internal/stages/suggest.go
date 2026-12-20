package stages

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

// Example 是一条已确认的用例，用来告诉模型哪些写法已经覆盖了。
type Example struct {
	Expect Expect
	Code   string
}

// SuggestInput 是一次用例生成的输入。
type SuggestInput struct {
	Spec     string
	Purpose  string
	Expect   Expect
	Existing []Example
	// Hint 是用户对这一批的额外要求，可为空。
	Hint  string
	Count int
}

// Suggestion 是模型给出的一条用例，Code 尚未经过用户确认。
type Suggestion struct {
	Title string `json:"title"`
	Code  string `json:"code"`
}

type suggestOutput struct {
	Cases []Suggestion `json:"cases"`
}

type exampleView struct {
	Invalid bool
	Code    string
}

// Suggest 让模型按规范生成一批供用户审阅的用例。无法补全成合法代码的用例被丢弃并记入警告。
// 它不读写 Session，可以在流水线之外单独调用。
func Suggest(ctx context.Context, d *Deps, in SuggestInput) ([]Suggestion, []string, error) {
	var existing []exampleView
	for _, e := range in.Existing {
		existing = append(existing, exampleView{Invalid: e.Expect == ExpectInvalid, Code: e.Code})
	}
	l := i18n.From(ctx)
	prompt, err := prompts.Render("suggest.tmpl", map[string]any{
		"Locale": l.Tag(),
		"Lang":   d.Lang.ID(), "Invalid": in.Expect == ExpectInvalid,
		"Spec": in.Spec, "Purpose": strings.TrimSpace(in.Purpose),
		"Existing": existing, "Hint": strings.TrimSpace(in.Hint), "Count": in.Count,
	})
	if err != nil {
		return nil, nil, err
	}
	req := llm.Request{
		Stage:      "suggest",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "suggest",
		Schema:     json.RawMessage(suggestSchema),
	}
	var out suggestOutput
	validate := func() error {
		if len(out.Cases) == 0 {
			return i18n.NewError("stages.empty_cases")
		}
		for i, c := range out.Cases {
			if strings.TrimSpace(c.Code) == "" {
				return i18n.NewError("stages.empty_code", i18n.Data{"Index": i})
			}
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return nil, nil, err
	}
	var kept []Suggestion
	var warnings []string
	for _, c := range out.Cases {
		code := strings.Trim(strings.ReplaceAll(c.Code, "\r\n", "\n"), "\n") + "\n"
		if _, err := d.Lang.Normalize(code); err != nil {
			warnings = append(warnings, l.T("stages.discard_suggestion", i18n.Data{"Title": c.Title, "Err": l.Error(err)}))
			continue
		}
		kept = append(kept, Suggestion{Title: strings.TrimSpace(c.Title), Code: code})
	}
	return kept, warnings, nil
}
