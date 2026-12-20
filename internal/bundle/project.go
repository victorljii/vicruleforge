package bundle

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// ProjectFiles 是 ast-grep 项目中的两个独立文件，不包含规范或项目配置。
type ProjectFiles struct {
	Rule string
	Test string
}

type projectFile struct {
	path   string
	staged string
	exists bool
}

// ExportProject 按主包 ID 命名。已有目标只检查路径和文件类型，不解析内容。
// 若需确认覆盖，返回两个路径和 os.ErrExist，不写入任何文件。
func (b Bundle) ExportProject(primary, ruleDir, testDir string, overwrite bool) (ProjectFiles, error) {
	var paths ProjectFiles
	id, err := b.validate()
	if err != nil {
		return paths, err
	}
	src, err := filepath.Abs(primary)
	if err != nil {
		return paths, err
	}
	paths.Rule, err = filepath.Abs(filepath.Join(ruleDir, id+".yml"))
	if err != nil {
		return paths, err
	}
	paths.Test, err = filepath.Abs(filepath.Join(testDir, id+"-test.yml"))
	if err != nil {
		return paths, err
	}
	files := []projectFile{{path: paths.Rule}, {path: paths.Test}}
	for i, f := range files {
		if rel, err := filepath.Rel(src, f.path); err == nil && filepath.IsLocal(rel) {
			return paths, i18n.NewError("bundle.nested_copy", i18n.Data{"Dir": src})
		}
		if err := checkDir(filepath.Dir(f.path)); err != nil {
			return paths, err
		}
		info, err := os.Lstat(f.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return paths, err
		}
		if !info.Mode().IsRegular() {
			return paths, i18n.NewError("bundle.invalid_file", i18n.Data{"Path": f.path})
		}
		files[i].exists = true
	}
	if !overwrite && (files[0].exists || files[1].exists) {
		return paths, os.ErrExist
	}

	defer func() {
		for _, f := range files {
			if f.staged != "" {
				_ = os.Remove(f.staged)
			}
		}
	}()
	// 两个目录可以位于不同卷上，各自在目标旁暂存，全部写完后才发布。
	for i, content := range []string{b.RuleYAML, b.TestsYAML} {
		dir := filepath.Dir(files[i].path)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return paths, err
		}
		tmp, err := os.CreateTemp(dir, ".vicruleforge-*")
		if err != nil {
			return paths, err
		}
		files[i].staged = tmp.Name()
		_, writeErr := tmp.WriteString(content)
		if err := errors.Join(writeErr, tmp.Close()); err != nil {
			return paths, err
		}
	}
	return paths, publishProject(files)
}

func publishProject(files []projectFile) error {
	var backups []string
	for i, f := range files {
		if err := f.install(); err != nil {
			for j := i - 1; j >= 0; j-- {
				err = withRollback(err, files[j].restore())
			}
			return err
		}
		if f.exists {
			backups = append(backups, f.staged+".old")
		}
	}
	var cleanup error
	for _, path := range backups {
		cleanup = errors.Join(cleanup, os.Remove(path))
	}
	return cleanup
}

func (f projectFile) install() error {
	if f.exists {
		info, err := os.Lstat(f.path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return i18n.NewError("bundle.invalid_file", i18n.Data{"Path": f.path})
		}
		if err := os.Rename(f.path, f.staged+".old"); err != nil {
			return err
		}
	} else {
		// 如果预检后有其他进程创建了同名文件，不能直接 Rename 覆盖。
		reserved, err := os.OpenFile(f.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if err := reserved.Close(); err != nil {
			return withRollback(err, os.Remove(f.path))
		}
	}
	if err := os.Rename(f.staged, f.path); err != nil {
		return withRollback(err, f.restore())
	}
	return nil
}

func (f projectFile) restore() error {
	if f.exists {
		return os.Rename(f.staged+".old", f.path)
	}
	return os.Remove(f.path)
}
