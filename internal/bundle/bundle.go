// Package bundle 读写由规则、测试用例和规范原文组成的独立规则包。
package bundle

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

// Bundle 保存同一条规则的规则定义、测试用例和规范原文。
type Bundle struct {
	RuleYAML, TestsYAML, Spec string
}

var names = [...]string{"rule.yml", "test.yml", "spec.md"}

func decode(text string, dst any) error {
	d := yaml.NewDecoder(strings.NewReader(text))
	if err := d.Decode(dst); err != nil {
		return err
	}
	if err := d.Decode(new(yaml.Node)); err != io.EOF {
		return i18n.NewError("bundle.single_document")
	}
	return nil
}

// Meta 读取并校验规则元信息，同时检查规则主体是否为空。
func (b Bundle) Meta() (rule.Meta, error) {
	var doc struct {
		rule.Meta `yaml:",inline"`
		Rule      map[string]any `yaml:"rule"`
	}
	if err := decode(b.RuleYAML, &doc); err != nil {
		return rule.Meta{}, i18n.Wrap(err, "bundle.parse_file", i18n.Data{"File": "rule.yml"})
	}
	if p := doc.Validate(); len(p) != 0 {
		return rule.Meta{}, i18n.Wrap(p, "bundle.invalid_rule")
	}
	if len(doc.Rule) == 0 {
		return rule.Meta{}, i18n.NewError("bundle.missing_rule")
	}
	return doc.Meta, nil
}

// Tests 解析规则包中的测试文件。
func (b Bundle) Tests() (rule.TestFile, error) {
	var tests rule.TestFile
	if err := decode(b.TestsYAML, &tests); err != nil {
		return rule.TestFile{}, i18n.Wrap(err, "bundle.parse_file", i18n.Data{"File": "test.yml"})
	}
	return tests, nil
}

func (b Bundle) validate() (string, error) {
	meta, err := b.Meta()
	if err != nil {
		return "", err
	}
	tests, err := b.Tests()
	if err != nil {
		return "", err
	}
	if tests.ID != meta.ID {
		return "", i18n.NewError("bundle.test_id_mismatch", i18n.Data{"TestID": tests.ID, "RuleID": meta.ID})
	}
	if strings.TrimSpace(b.Spec) == "" {
		return "", i18n.NewError("bundle.empty_spec")
	}
	return meta.ID, nil
}

// 检查目录及其上级，避免沿链接读写其他位置；允许新建路径尚不存在。
func checkDir(dir string) error {
	if dir == "" {
		return i18n.NewError("bundle.empty_dir")
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for ; path != filepath.Dir(path); path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return i18n.NewError("bundle.invalid_dir", i18n.Data{"Path": path})
		}
	}
	return nil
}

func openDir(dir string) (*os.Root, error) {
	if err := checkDir(dir); err != nil {
		return nil, err
	}
	return os.OpenRoot(filepath.Clean(dir))
}

// Load 允许外部目录名与规则 ID 不同，不改写文件内容。
func Load(dir string) (Bundle, error) {
	return load(dir, "")
}

func load(dir, wantID string) (Bundle, error) {
	root, err := openDir(dir)
	if err != nil {
		return Bundle{}, err
	}
	defer root.Close()
	var b Bundle
	for i, dst := range []*string{&b.RuleYAML, &b.TestsYAML, &b.Spec} {
		info, err := root.Lstat(names[i])
		if err != nil {
			return Bundle{}, err
		}
		if !info.Mode().IsRegular() {
			return Bundle{}, i18n.NewError("bundle.invalid_file", i18n.Data{"Path": names[i]})
		}
		data, err := root.ReadFile(names[i])
		if err != nil {
			return Bundle{}, err
		}
		*dst = string(data)
	}
	id, err := b.validate()
	if err != nil {
		return Bundle{}, err
	}
	if wantID != "" && id != wantID {
		return Bundle{}, i18n.NewError("bundle.id_mismatch", i18n.Data{"ID": id, "Expected": wantID})
	}
	return b, nil
}

// List 按目录名排序，只返回主目录下名称与 ID 相符的有效规则包。
func List(root string) ([]string, error) {
	if err := checkDir(root); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Clean(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if !entry.IsDir() || !rule.ValidID(entry.Name()) {
			continue
		}
		if _, err := load(filepath.Join(root, entry.Name()), entry.Name()); err == nil {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}

// Save 在同一文件系统内写完新包后再发布。
func (b Bundle) Save(dir string, overwrite bool) (err error) {
	id, err := b.validate()
	if err != nil {
		return err
	}
	if err := checkDir(dir); err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	create := errors.Is(err, os.ErrNotExist)
	if err != nil && !create {
		return err
	}
	var old Bundle
	if !create && (overwrite || len(entries) != 0) {
		if !overwrite {
			return i18n.Wrap(os.ErrExist, "bundle.exists", i18n.Data{"Dir": dir})
		}
		old, err = existing(dir, entries, id)
		if err != nil {
			return err
		}
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".bundle-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = withRollback(err, removeFiles(stage))
		}
	}()
	if err := b.write(stage, false); err != nil {
		return err
	}
	if create {
		return os.Rename(stage, dir)
	}
	return old.swap(dir, stage)
}

func existing(dir string, entries []os.DirEntry, id string) (Bundle, error) {
	if len(entries) != len(names) {
		return Bundle{}, i18n.NewError("bundle.unexpected_files", i18n.Data{"Dir": dir})
	}
	return load(dir, id)
}

// Delete 只接受完整且不含其他文件的规则包。
func Delete(dir string) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	old, err := existing(dir, entries, "")
	if err != nil {
		return err
	}
	return old.swap(dir, "")
}

// errors.Join 的 Error() 会固定为英文。保留两个原因，展示时再分别翻译。
type rollbackError struct{ cause, rollback error }

func (e *rollbackError) Unwrap() []error { return []error{e.cause, e.rollback} }
func (e *rollbackError) Error() string   { return e.Localize(i18n.Locale{}) }
func (e *rollbackError) Localize(l i18n.Locale) string {
	return l.Error(e.cause) + "\n" + l.Error(e.rollback)
}

func withRollback(cause, rollback error) error {
	if rollback == nil {
		return cause
	}
	return &rollbackError{cause, rollback}
}

// 先移走旧目录；发布或清理失败时恢复原包。空 next 表示删除。
func (b Bundle) swap(dir, next string) error {
	old := filepath.Join(filepath.Dir(dir), ".old-"+rand.Text())
	if err := os.Rename(dir, old); err != nil {
		return err
	}
	// 防止检查后目录被替换，尤其不能清理新建时碰到的其他文件。
	entries, err := os.ReadDir(old)
	if err == nil && b != (Bundle{}) {
		var current Bundle
		current, err = existing(old, entries, "")
		if err == nil && current != b {
			err = i18n.NewError("bundle.source_changed")
		}
	} else if err == nil && len(entries) != 0 {
		err = os.ErrExist
	}
	if err != nil {
		return withRollback(err, os.Rename(old, dir))
	}
	if next != "" {
		if err := os.Rename(next, dir); err != nil {
			return withRollback(err, os.Rename(old, dir))
		}
	}
	if err := removeFiles(old); err != nil {
		// 清理可能已部分完成，只补回已移除的文件。
		if b != (Bundle{}) {
			err = withRollback(err, b.write(old, true))
		}
		if next != "" {
			if undo := os.Rename(dir, next); undo != nil {
				return withRollback(err, undo)
			}
		}
		return withRollback(err, os.Rename(old, dir))
	}
	return nil
}

func (b Bundle) write(dir string, restore bool) error {
	root, err := openDir(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for i, text := range []string{b.RuleYAML, b.TestsYAML, b.Spec} {
		f, err := root.OpenFile(names[i], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if restore && errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(text)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

// 仅清理三个已知文件和空目录，不递归删除。
func removeFiles(dir string) error {
	root, err := openDir(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			root.Close()
			return err
		}
	}
	root.Close()
	return os.Remove(dir)
}
