package wizard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
)

// 主规则包成功落盘即完成本次草稿。额外副本是独立操作，失败不回滚主包。
func (w *Wizard) save(d *draft.Draft) error {
	b := bundle.Bundle{RuleYAML: d.Result.RuleYAML, TestsYAML: d.Result.TestsYAML, Spec: d.Spec}
	dir := filepath.Join(w.BundlesDir, d.ID)
	if d.Revision != nil && d.Revision.Dir != "" {
		dir = d.Revision.Dir
	}
	if err := w.writeBundle(b, dir, d.Revision); err != nil {
		return err
	}
	w.printf("已保存规则包：%s\n", dir)
	if err := w.Store.Delete(d.ID); err != nil {
		w.printf("警告：%v\n", err)
	}
	err := w.extraCopy(b, d.ID, dir)
	if errors.Is(err, ask.ErrCanceled) {
		w.printf("已取消额外保存，主规则包不受影响。\n")
		return nil
	}
	if err != nil {
		return fmt.Errorf("主规则包已保存到 %s，额外副本保存失败：%w", dir, err)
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
	key, err := w.Ask.Choose(dir+" 已存在，是否覆盖整个规则包？", []ask.Choice{
		{Key: "cancel", Label: "取消（保留原包）"},
		{Key: "overwrite", Label: "确认覆盖"},
	})
	if err != nil {
		return err
	}
	if key != "overwrite" {
		return ask.ErrCanceled
	}
	if rev != nil && rev.Dir != "" {
		if err := rev.CheckSource(); err != nil {
			return err
		}
	}
	return b.Save(dir, true)
}

func (w *Wizard) extraCopy(b bundle.Bundle, id, primary string) error {
	parent := w.ExtraDir
	if parent == "" {
		key, err := w.Ask.Choose("是否额外保存一份到其他目录？", []ask.Choice{
			{Key: "none", Label: "不需要"},
			{Key: "cwd", Label: "保存到当前目录"},
			{Key: "other", Label: "指定其他目录"},
		})
		if err != nil || key == "none" {
			return err
		}
		if key == "other" {
			parent, err = w.Ask.Text(ask.Text{
				Title: "保存到哪个目录？", Hint: "将在该目录下创建 " + id + " 子目录",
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
		w.printf("与主规则包目录相同，跳过额外保存。\n")
		return nil
	}
	if err := w.writeBundle(b, dir, nil); err != nil {
		return err
	}
	w.printf("已保存额外副本：%s\n", dir)
	return nil
}
