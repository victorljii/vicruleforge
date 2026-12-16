package wizard

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/caseref"
	"github.com/victorljii/vicruleforge/internal/draft"
)

const previewLines = 3

var expectLabel = map[string]string{draft.ExpectInvalid: "违规", draft.ExpectValid: "合规"}

// aiCommand 是用例输入框里触发 AI 生成的指令。
const aiCommand = "?ai"

// addCases 逐条录入用例，留空提交时结束；违规用例至少要有一条。
func (w *Wizard) addCases(ctx context.Context, d *draft.Draft, expect string) error {
	label := expectLabel[expect]
	for {
		n := d.Count(expect) + 1
		hint := "输入 @文件 或 @文件#起-止 引用代码，也可以直接粘贴一段代码"
		if w.Suggest != nil {
			hint += "，输入 " + aiCommand + " 让 AI 生成"
		}
		if expect == draft.ExpectInvalid && n == 1 {
			hint += "。至少需要一条"
		} else {
			hint += "。留空回车结束"
		}
		var c draft.Case
		v, err := w.Ask.Text(ask.Text{
			Title:      fmt.Sprintf("第 %d 条%s用例", n, label),
			Hint:       hint,
			Multiline:  true,
			Complete:   ask.CompleteFiles,
			Extensions: w.language.Extensions(),
			Validate: func(v string) error {
				switch strings.TrimSpace(v) {
				case "":
					if expect == draft.ExpectInvalid && d.Count(expect) == 0 {
						return errors.New("至少需要一条违规用例")
					}
					return nil
				case aiCommand:
					if w.Suggest == nil {
						return errors.New("当前没有配置 AI 生成用例")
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
			return draft.Case{}, fmt.Errorf("所选行不是完整的代码片段，请调整行号：%v", err)
		}
		return draft.Case{Expect: expect, Source: ref.String(), Code: code}, nil
	}
	if _, err := w.language.Normalize(v); err != nil {
		return draft.Case{}, fmt.Errorf("代码无法解析：%v", err)
	}
	code := strings.Trim(strings.ReplaceAll(v, "\r\n", "\n"), "\n") + "\n"
	return draft.Case{Expect: expect, Source: draft.SourcePaste, Code: code}, nil
}

func sourceLabel(source string) string {
	switch source {
	case draft.SourcePaste:
		return "粘贴"
	case draft.SourceAI:
		return "AI 生成"
	}
	return source
}

func (w *Wizard) printCase(c draft.Case, n int) {
	source := sourceLabel(c.Source)
	lines := strings.Split(strings.TrimRight(c.Code, "\n"), "\n")
	w.printf("已添加%s用例 #%d：%s，%d 行\n", expectLabel[c.Expect], n, source, len(lines))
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
			source = sourceLabel(source) + " " + firstLine(c.Code, 40)
		}
		choices = append(choices, ask.Choice{
			Key:   fmt.Sprint(i),
			Label: fmt.Sprintf("%s #%d：%s", expectLabel[c.Expect], counts[c.Expect], source),
		})
	}
	choices = append(choices, ask.Choice{Key: "cancel", Label: "不删除"})
	key, err := w.Ask.Choose("删除哪一条用例？", choices)
	if err != nil || key == "cancel" {
		return err
	}
	var i int
	if _, err := fmt.Sscan(key, &i); err != nil || i < 0 || i >= len(d.Cases) ||
		(d.Revision != nil && i < d.Revision.LockedCases) {
		return fmt.Errorf("无效的选择 %q", key)
	}
	d.Cases = append(d.Cases[:i], d.Cases[i+1:]...)
	return w.changed(d)
}
