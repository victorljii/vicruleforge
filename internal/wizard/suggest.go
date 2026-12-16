package wizard

import (
	"context"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/lang"
)

// Suggestion 是一条待审阅的用例。
type Suggestion struct {
	Title string
	Code  string
}

// SuggestRequest 是一次生成请求。Existing 用来避开已经确认的写法。
type SuggestRequest struct {
	ID     string
	Spec   string
	Expect string
	// Existing 是草稿里全部已确认的用例，AI 应当覆盖它们没有出现的写法。
	Existing []draft.Case
	Hint     string
}

// Suggester 让 AI 生成一批用例，返回的代码都已经能补全成合法源码。
type Suggester func(ctx context.Context, l lang.Language, req SuggestRequest) ([]Suggestion, error)

// suggestCases 让 AI 生成一批用例并逐条审阅，用户可以要求再生成一批。
// 调用失败只提示，不中断向导。
func (w *Wizard) suggestCases(ctx context.Context, d *draft.Draft, expect string) error {
	label := expectLabel[expect]
	hint := ""
	for {
		w.printf("正在让 AI 生成%s用例…\n", label)
		sugs, err := w.Suggest(ctx, w.language, SuggestRequest{
			ID: d.ID, Spec: d.Spec, Expect: expect, Existing: d.Cases, Hint: hint,
		})
		if err != nil {
			if ctx.Err() != nil {
				return ask.ErrCanceled
			}
			w.printf("AI 生成失败：%v\n", err)
			return nil
		}
		kept := 0
		if len(sugs) == 0 {
			w.printf("AI 没有给出可用的用例。\n")
		} else if kept, err = w.reviewSuggestions(d, expect, sugs); err != nil {
			return err
		}
		key, err := w.Ask.Choose(fmt.Sprintf("这一批保留了 %d 条，接下来？", kept), []ask.Choice{
			{Key: "done", Label: "继续"},
			{Key: "more", Label: "再生成一批"},
		})
		if err != nil {
			return err
		}
		if key == "done" {
			return nil
		}
		hint, err = w.Ask.Text(ask.Text{
			Title: "对下一批有什么要求？",
			Hint:  "可以留空，例如：多来几个嵌套在 if 里的",
		})
		if err != nil {
			return err
		}
	}
}

func (w *Wizard) reviewSuggestions(d *draft.Draft, expect string, sugs []Suggestion) (int, error) {
	label := expectLabel[expect]
	kept := 0
	for i, s := range sugs {
		w.printf("\nAI 建议的%s用例 %d/%d：%s\n", label, i+1, len(sugs), s.Title)
		for _, l := range strings.Split(strings.TrimRight(s.Code, "\n"), "\n") {
			w.printf("    %s\n", l)
		}
		key, err := w.Ask.Choose("怎么处理这条用例？", []ask.Choice{
			{Key: "keep", Label: "保留"},
			{Key: "edit", Label: "修改后保留"},
			{Key: "drop", Label: "丢弃"},
			{Key: "drop_rest", Label: "丢弃剩下的全部"},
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
		w.printf("已保留为%s用例 #%d\n", label, d.Count(expect))
	}
	return kept, nil
}

func (w *Wizard) editSuggestion(s Suggestion, expect string) (draft.Case, error) {
	var c draft.Case
	_, err := w.Ask.Text(ask.Text{
		Title:      "修改这条用例",
		Hint:       "回车提交，Alt+Enter 换行；也可以改成 @文件 引用",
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
