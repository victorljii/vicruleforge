package wizard

import (
	"context"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
)

// Suggestion 是一条待审阅的用例。
type Suggestion struct {
	Title string
	Code  string
}

// SuggestRequest 是一次生成请求。Existing 用来避开已经确认的写法。
type SuggestRequest struct {
	ID      string
	Spec    string
	Purpose string
	Expect  string
	// Existing 是草稿里全部已确认的用例，AI 应当覆盖它们没有出现的写法。
	Existing []draft.Case
	Hint     string
}

// Suggester 让 AI 生成一批用例，返回的代码都已经能补全成合法源码。
type Suggester func(ctx context.Context, l lang.Language, req SuggestRequest) ([]Suggestion, error)

// suggestCases 让 AI 生成一批用例并逐条审阅，用户可以要求再生成一批。
// 调用失败只提示，不中断向导。
func (w *Wizard) suggestCases(ctx context.Context, d *draft.Draft, expect string) error {
	hint := ""
	for {
		w.line("wizard.suggest.start", i18n.Data{"Invalid": expect == draft.ExpectInvalid})
		sugs, err := w.Suggest(ctx, w.language, SuggestRequest{
			ID: d.ID, Spec: d.Document().Convention(), Purpose: d.Purpose,
			Expect: expect, Existing: d.Cases, Hint: hint,
		})
		if err != nil {
			if ctx.Err() != nil {
				return ask.ErrCanceled
			}
			w.line("wizard.suggest.failed", i18n.Data{"Err": w.Locale.Error(err)})
			return nil
		}
		kept := 0
		if len(sugs) == 0 {
			w.line("wizard.suggest.empty")
		} else if kept, err = w.reviewSuggestions(d, expect, sugs); err != nil {
			return err
		}
		key, err := w.Ask.Choose(w.Locale.T("wizard.suggest.next", i18n.Data{"Count": kept}), []ask.Choice{
			w.choice("done", "wizard.suggest.done"),
			w.choice("more", "wizard.suggest.more"),
		})
		if err != nil {
			return err
		}
		if key == "done" {
			return nil
		}
		hint, err = w.Ask.Text(ask.Text{
			Title: w.Locale.T("wizard.suggest.request"),
			Hint:  w.Locale.T("wizard.suggest.hint"),
		})
		if err != nil {
			return err
		}
	}
}

func (w *Wizard) reviewSuggestions(d *draft.Draft, expect string, sugs []Suggestion) (int, error) {
	invalid := expect == draft.ExpectInvalid
	kept := 0
	for i, s := range sugs {
		w.printf("\n")
		w.line("wizard.suggest.preview", i18n.Data{
			"Invalid": invalid, "Number": i + 1, "Total": len(sugs), "Title": s.Title,
		})
		for _, l := range strings.Split(strings.TrimRight(s.Code, "\n"), "\n") {
			w.printf("    %s\n", l)
		}
		key, err := w.Ask.Choose(w.Locale.T("wizard.suggest.choose"), []ask.Choice{
			w.choice("keep", "wizard.suggest.keep"),
			w.choice("edit", "wizard.suggest.edit"),
			w.choice("drop", "wizard.suggest.drop"),
			w.choice("drop_rest", "wizard.suggest.drop_rest"),
		})
		if err != nil {
			return kept, err
		}
		var c draft.Case
		switch key {
		case "keep":
			c = draft.Case{Expect: expect, Source: draft.SourceAI, Code: s.Code}
		case "edit":
			if c, err = w.editSuggestion(s, expect); err != nil {
				return kept, err
			}
		case "drop":
			continue
		default:
			return kept, nil
		}
		d.Cases = append(d.Cases, c)
		if err := w.changed(d); err != nil {
			return kept, err
		}
		kept++
		w.line("wizard.suggest.kept", i18n.Data{"Invalid": invalid, "Number": d.Count(expect)})
	}
	return kept, nil
}

func (w *Wizard) editSuggestion(s Suggestion, expect string) (draft.Case, error) {
	var c draft.Case
	_, err := w.Ask.Text(ask.Text{
		Title:      w.Locale.T("wizard.suggest.edit_title"),
		Hint:       w.Locale.T("wizard.suggest.edit_hint"),
		Default:    strings.TrimRight(s.Code, "\n"),
		Multiline:  true,
		Complete:   ask.CompleteFiles,
		Extensions: w.language.Extensions(),
		Validate: func(v string) error {
			var err error
			c, err = w.parseCase(v, expect)
			return err
		},
	})
	if err != nil {
		return draft.Case{}, err
	}
	if c.Source == draft.SourcePaste {
		c.Source = draft.SourceAI
	}
	return c, nil
}
