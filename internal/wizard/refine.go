package wizard

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
)

// Refine 与 new 共用录入、校验和审阅流程，但永远不会从头生成或接管另一来源的草稿。
func (w Wizard) Refine(ctx context.Context, dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	b, err := bundle.Load(dir)
	if err != nil {
		return err
	}
	d, err := draft.ForRefine(dir, b)
	if err != nil {
		return err
	}
	primary, err := filepath.Abs(filepath.Join(w.BundlesDir, d.ID))
	if err != nil {
		return err
	}
	d.Revision.Primary = primary == dir
	w.language, err = w.Languages.Get(d.Language)
	if err != nil {
		return err
	}
	old, err := w.Store.Load(d.ID)
	switch {
	case errors.Is(err, draft.ErrNotFound):
		if err := w.Store.Save(d); err != nil {
			return err
		}
	case err != nil:
		return err
	case old.Revision == nil || old.Revision.Dir != dir && !(old.Revision.Primary && d.Revision.Primary):
		return fmt.Errorf("已有其他来源的同名草稿 %s，请先完成或删除该草稿", d.ID)
	default:
		// 整个便携目录搬迁时，允许同一主包随工具移动，仍校验三份文件的内容。
		old.Revision.Dir = dir
		if err := old.Revision.CheckSource(); err != nil {
			return err
		}
		key, err := w.Ask.Choose("已有草稿，是否继续迭代 "+d.ID+"？", []ask.Choice{
			{Key: "continue", Label: "继续迭代"}, {Key: "quit", Label: "退出（保留草稿）"},
		})
		if err != nil || key != "continue" {
			if err == nil {
				err = ErrAborted
			}
			return w.finish(err, old)
		}
		d = old
	}
	w.printf("正在迭代：%s\n原有 %d 条用例受保护。先验证已有规则，有漏报或误报时再修复。\n", dir, d.Revision.LockedCases)
	return w.finish(w.fill(ctx, d), d)
}

func (w *Wizard) appendSpec(d *draft.Draft) error {
	text, err := w.Ask.Text(ask.Text{
		Title: "补充规范（保留原文）", Multiline: true,
		Hint: "若需改变匹配行为，请同时添加能体现新要求的违规或合规用例。",
	})
	if err != nil || strings.TrimSpace(text) == "" {
		return err
	}
	d.AppendSpec(text)
	return w.changed(d)
}

// 从 new 的验证结果直接进入迭代，包含模型补充的用例，无需先导出。
func (w *Wizard) beginRevision(d *draft.Draft) error {
	b := bundle.Bundle{Spec: d.Spec, RuleYAML: d.Result.RuleYAML, TestsYAML: d.Result.TestsYAML}
	next, err := draft.ForRefine("", b)
	if err != nil {
		return err
	}
	next.Result = d.Result
	*d = *next
	return w.Store.Save(d)
}

// 每个文件仅展示首尾公共行之间的替换区间，避免在大用例集上构造二次方的差异矩阵。
func (w *Wizard) showChanges(d *draft.Draft) error {
	old, err := bundle.Load(d.Revision.Dir)
	if err != nil {
		return err
	}
	for _, f := range []struct{ name, before, after string }{
		{"rule.yml", old.RuleYAML, d.Result.RuleYAML},
		{"test.yml", old.TestsYAML, d.Result.TestsYAML},
		{"spec.md", old.Spec, d.Spec},
	} {
		if f.before == f.after {
			w.printf("%s：未修改\n", f.name)
			continue
		}
		a, b := strings.Split(f.before, "\n"), strings.Split(f.after, "\n")
		start := 0
		for start < min(len(a), len(b)) && a[start] == b[start] {
			start++
		}
		for len(a) > start && len(b) > start && a[len(a)-1] == b[len(b)-1] {
			a, b = a[:len(a)-1], b[:len(b)-1]
		}
		w.printf("\n%s（从第 %d 行开始替换）\n", f.name, start+1)
		for _, line := range a[start:] {
			w.printf("-%s\n", line)
		}
		for _, line := range b[start:] {
			w.printf("+%s\n", line)
		}
	}
	return nil
}
