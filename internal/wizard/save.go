package wizard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

// 主规则包成功落盘即完成本次草稿。额外副本是独立操作，失败不回滚主包。
func (w *Wizard) save(d *draft.Draft) error {
	b := bundle.Bundle{RuleYAML: d.Result.RuleYAML, TestsYAML: d.Result.TestsYAML, Spec: d.Document().Markdown()}
	dir := filepath.Join(w.BundlesDir, d.ID)
	if d.Revision != nil && d.Revision.Dir != "" {
		dir = d.Revision.Dir
	}
	if err := w.writeBundle(b, dir, d.Revision); err != nil {
		return err
	}
	w.line("wizard.save.saved", i18n.Data{"Dir": dir})
	if err := w.Store.Delete(d.ID); err != nil {
		w.line("wizard.save.warning", i18n.Data{"Err": w.Locale.Error(err)})
	}
	err := w.extraCopy(b, d.ID, dir)
	if errors.Is(err, ask.ErrCanceled) {
		w.line("wizard.save.canceled")
		return nil
	}
	if err != nil {
		return i18n.Wrap(err, "wizard.save.failed", i18n.Data{"Dir": dir})
	}
	return nil
}

func (w *Wizard) writeBundle(b bundle.Bundle, dir string, rev *draft.Revision) error {
	_, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) && (rev == nil || rev.Dir == "") {
		return b.Save(dir, false)
	}
	if err != nil {
		return err
	}
	if err := ConfirmOverwrite(w.Ask, w.Locale, dir); err != nil {
		return err
	}
	if rev != nil && rev.Dir != "" {
		if err := rev.CheckSource(); err != nil {
			return err
		}
	}
	return b.Save(dir, true)
}

// ConfirmOverwrite 为每个实际写入的目录单独确认，默认保留原包。
func ConfirmOverwrite(prompt ask.Prompter, l i18n.Locale, dir string) error {
	key, err := prompt.Choose(l.T("wizard.save.overwrite", i18n.Data{"Dir": dir}), []ask.Choice{
		{Key: "cancel", Label: l.T("wizard.save.cancel")},
		{Key: "overwrite", Label: l.T("wizard.confirm_overwrite")},
	})
	if err != nil {
		return err
	}
	if key != "overwrite" {
		return ask.ErrCanceled
	}
	return nil
}

func (w *Wizard) extraCopy(b bundle.Bundle, id, primary string) error {
	parent := w.ExtraDir
	if parent == "" {
		key, err := w.Ask.Choose(w.Locale.T("wizard.save.extra"), []ask.Choice{
			w.choice("none", "wizard.save.none"),
			w.choice("cwd", "wizard.save.cwd"),
			w.choice("other", "wizard.save.other"),
		})
		if err != nil || key == "none" {
			return err
		}
		if key == "other" {
			parent, err = w.Ask.Text(ask.Text{
				Title:    w.Locale.T("wizard.save.directory"),
				Hint:     w.Locale.T("wizard.save.hint", i18n.Data{"ID": id}),
				Complete: ask.CompleteDirs,
			})
			if err != nil {
				return err
			}
		}
	}
	parent = strings.Trim(strings.TrimSpace(parent), `"`)
	if !filepath.IsAbs(parent) {
		parent = filepath.Join(w.Cwd, parent)
	}
	dir, err := bundle.CopyDir(primary, parent, id)
	if err != nil {
		return err
	}
	if dir == "" {
		w.line("wizard.save.same")
		return nil
	}
	if err := w.writeBundle(b, dir, nil); err != nil {
		return err
	}
	w.line("wizard.save.copied", i18n.Data{"Dir": dir})
	return nil
}
