package wizard

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/caseref"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

const previewLines = 3

// aiCommand 是用例输入框里触发 AI 生成的指令。
const aiCommand = "?ai"

// addCases 逐条录入用例，留空提交时结束；违规用例至少要有一条。
func (w *Wizard) addCases(ctx context.Context, d *draft.Draft, expect string) error {
	invalid := expect == draft.ExpectInvalid
	for {
		n := d.Count(expect) + 1
		hint := w.Locale.T("wizard.case.hint", i18n.Data{
			"AI": w.Suggest != nil, "Command": aiCommand, "Required": invalid && n == 1,
		})
		var c draft.Case
		v, err := w.Ask.Text(ask.Text{
			Title:      w.Locale.T("wizard.case.title", i18n.Data{"Number": n, "Invalid": invalid}),
			Hint:       hint,
			Multiline:  true,
			Complete:   ask.CompleteFiles,
			Extensions: w.language.Extensions(),
			Validate: func(v string) error {
				switch strings.TrimSpace(v) {
				case "":
					if invalid && d.Count(expect) == 0 {
						return i18n.NewError("wizard.case.required")
					}
					return nil
				case aiCommand:
					if w.Suggest == nil {
						return i18n.NewError("wizard.case.no_ai")
					}
					return nil
				}
				var err error
				c, err = w.parseCase(v, expect)
				return err
			},
		})
		if err != nil {
			return err
		}
		switch strings.TrimSpace(v) {
		case "":
			return nil
		case aiCommand:
			if err := w.suggestCases(ctx, d, expect); err != nil {
				return err
			}
			continue
		}
		d.Cases = append(d.Cases, c)
		if err := w.changed(d); err != nil {
			return err
		}
		w.printCase(c, n)
	}
}

// 注解后可以跟参数、空格或换行，Kotlin 还允许 @file:[...] 分组注解。
var annotation = regexp.MustCompile(`^@([\pL_][\pL\pN_.:]*)(?:\s|\(|\[)`)

func (w *Wizard) isFileRef(v string) bool {
	if !caseref.IsRef(v) {
		return false
	}
	if w.language.ID() != "java" && w.language.ID() != "kotlin" {
		return true
	}
	v = strings.TrimSpace(v)
	m := annotation.FindStringSubmatch(v)
	if m == nil {
		return true
	}
	// @Demo.java 后再粘贴代码仍属于混合输入，交给 caseref.Parse 报错。
	exts := w.language.Extensions()
	return slices.Contains(exts, filepath.Ext(m[1])) || slices.Contains(exts, filepath.Ext(v))
}

// parseCase 把一次输入变成一条用例：要么一个 @ 引用，要么一段代码。
func (w *Wizard) parseCase(v, expect string) (draft.Case, error) {
	if w.isFileRef(v) {
		ref, err := caseref.Parse(v)
		if err != nil {
			return draft.Case{}, err
		}
		code, err := caseref.Read(w.Cwd, ref)
		if err != nil {
			return draft.Case{}, err
		}
		if _, err := w.language.Normalize(code); err != nil {
			return draft.Case{}, i18n.Wrap(err, "wizard.case.incomplete")
		}
		return draft.Case{Expect: expect, Source: ref.String(), Code: code}, nil
	}
	if _, err := w.language.Normalize(v); err != nil {
		return draft.Case{}, i18n.Wrap(err, "wizard.case.parse")
	}
	code := strings.Trim(strings.ReplaceAll(v, "\r\n", "\n"), "\n") + "\n"
	return draft.Case{Expect: expect, Source: draft.SourcePaste, Code: code}, nil
}

func (w *Wizard) sourceLabel(source string) string {
	switch source {
	case draft.SourcePaste:
		return w.Locale.T("wizard.case.pasted")
	case draft.SourceAI:
		return w.Locale.T("wizard.case.generated")
	}
	return source
}

func (w *Wizard) printCase(c draft.Case, n int) {
	lines := strings.Split(strings.TrimRight(c.Code, "\n"), "\n")
	w.line("wizard.case.added", i18n.Data{
		"Invalid": c.Expect == draft.ExpectInvalid, "Number": n, "Source": w.sourceLabel(c.Source), "Count": len(lines),
	})
	for i, l := range lines {
		if i == previewLines {
			w.printf("    …\n")
			break
		}
		w.printf("    %s\n", l)
	}
}

func (w *Wizard) removeCase(d *draft.Draft) error {
	choices := make([]ask.Choice, 0, len(d.Cases)+1)
	counts := map[string]int{}
	for i, c := range d.Cases {
		counts[c.Expect]++
		if d.Revision != nil && i < d.Revision.LockedCases {
			continue
		}
		source := c.Source
		if source == draft.SourcePaste || source == draft.SourceAI {
			source = w.sourceLabel(source) + " " + firstLine(c.Code, 40)
		}
		choices = append(choices, ask.Choice{
			Key: fmt.Sprint(i),
			Label: w.Locale.T("wizard.case.option", i18n.Data{
				"Invalid": c.Expect == draft.ExpectInvalid, "Number": counts[c.Expect], "Source": source,
			}),
		})
	}
	choices = append(choices, w.choice("cancel", "wizard.case.keep_all"))
	key, err := w.Ask.Choose(w.Locale.T("wizard.case.remove"), choices)
	if err != nil || key == "cancel" {
		return err
	}
	var i int
	if _, err := fmt.Sscan(key, &i); err != nil || i < 0 || i >= len(d.Cases) ||
		(d.Revision != nil && i < d.Revision.LockedCases) {
		return i18n.NewError("wizard.case.invalid_choice", i18n.Data{"Key": strconv.Quote(key)})
	}
	d.Cases = append(d.Cases[:i], d.Cases[i+1:]...)
	return w.changed(d)
}
