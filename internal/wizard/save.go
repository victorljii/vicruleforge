package wizard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
)

// save 询问目录并写入规则和测试文件，成功后删除草稿。
func (w *Wizard) save(d *draft.Draft) error {
	for {
		v, err := w.Ask.Text(ask.Text{
			Title:    "保存到哪个目录？",
			Hint:     fmt.Sprintf("将写入 %s.yml 和 %s-test.yml。留空回车表示当前目录，Tab 补全目录", d.ID, d.ID),
			Complete: ask.CompleteDirs,
		})
		if err != nil {
			return err
		}
		dir := w.resolveDir(v)
		rulePath := filepath.Join(dir, d.ID+".yml")
		testPath := filepath.Join(dir, d.ID+"-test.yml")
		var existing []string
		for _, p := range []string{rulePath, testPath} {
			if _, err := os.Stat(p); err == nil {
				existing = append(existing, w.display(p))
			}
		}
		if len(existing) > 0 {
			key, err := w.Ask.Choose(strings.Join(existing, "、")+" 已存在，怎么处理？", []ask.Choice{
				{Key: "overwrite", Label: "覆盖"},
				{Key: "other", Label: "换一个目录"},
			})
			if err != nil {
				return err
			}
			if key != "overwrite" {
				continue
			}
		}
		if err := writeFiles(dir, map[string]string{
			rulePath: d.Result.RuleYAML,
			testPath: d.Result.TestsYAML,
		}); err != nil {
			w.printf("保存失败：%v\n", err)
			continue
		}
		if err := w.Store.Delete(d.ID); err != nil {
			w.printf("警告：%v\n", err)
		}
		w.printf("\n已保存：\n  %s\n  %s\n", w.display(rulePath), w.display(testPath))
		w.printf("\n用法：\n  ast-grep scan -r %s <代码目录>\n", w.display(rulePath))
		w.printf("  或者把规则文件放进项目 sgconfig.yml 配置的规则目录、测试文件放进测试目录，" +
			"然后运行 ast-grep scan 和 ast-grep test --skip-snapshot-tests\n")
		return nil
	}
}

func (w *Wizard) resolveDir(v string) string {
	dir := strings.Trim(strings.TrimSpace(v), `"`)
	if dir == "" {
		return w.Cwd
	}
	dir = filepath.FromSlash(dir)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(w.Cwd, dir)
	}
	return dir
}

// display 尽量把路径显示成相对当前目录的形式。
func (w *Wizard) display(p string) string {
	if rel, err := filepath.Rel(w.Cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return p
}

func writeFiles(dir string, files map[string]string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var errs []error
	for p, content := range files {
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
