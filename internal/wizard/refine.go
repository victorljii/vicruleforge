package wizard

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Refine 与 new 共用录入、校验和审阅流程，但永远不会从头生成或接管另一来源的草稿。
func (w Wizard) Refine(ctx context.Context, dir string) error {
	ctx = w.withLocale(ctx)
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
		return i18n.NewError("wizard.refine.conflict", i18n.Data{"ID": d.ID})
	default:
		// 整个便携目录搬迁时，允许同一主包随工具移动，仍校验三份文件的内容。
		old.Revision.Dir = dir
		if err := old.Revision.CheckSource(); err != nil {
			return err
		}
		key, err := w.Ask.Choose(w.Locale.T("wizard.refine.resume", i18n.Data{"ID": d.ID}), []ask.Choice{
			w.choice("continue", "wizard.refine.continue"), w.choice("quit", "wizard.quit"),
		})
		if err != nil || key != "continue" {
			if err == nil {
				err = ErrAborted
			}
			return w.finish(err, old)
		}
		d = old
	}
	w.line("wizard.refine.start", i18n.Data{"Dir": dir, "Count": d.Revision.LockedCases})
	return w.finish(w.fill(ctx, d), d)
}

func (w *Wizard) appendSpec(d *draft.Draft) error {
	text, err := w.Ask.Text(ask.Text{
		Title: w.Locale.T("wizard.refine.append"), Multiline: true,
		Hint:     w.Locale.T("wizard.refine.hint"),
		Validate: bundle.ValidateSpecText,
	})
	if err != nil || strings.TrimSpace(text) == "" {
		return err
	}
	d.AppendSpec(text)
	return w.changed(d)
}

// 从 new 的验证结果直接进入迭代，包含模型补充的用例，无需先导出。
func (w *Wizard) beginRevision(d *draft.Draft) error {
	b := bundle.Bundle{Spec: d.Document().Markdown(), RuleYAML: d.Result.RuleYAML, TestsYAML: d.Result.TestsYAML}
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
		{"spec.md", old.Spec, d.Document().Markdown()},
	} {
		if f.before == f.after {
			w.line("wizard.refine.unchanged", i18n.Data{"File": f.name})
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
		w.printf("\n")
		w.line("wizard.refine.diff", i18n.Data{"File": f.name, "Line": start + 1})
		for _, line := range a[start:] {
			w.printf("-%s\n", line)
		}
		for _, line := range b[start:] {
			w.printf("+%s\n", line)
		}
	}
	return nil
}
