// Package bundle 读写由规则、测试用例和规范原文组成的独立规则包。
package bundle

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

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
		return errors.New("只允许一份 YAML 文档")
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
		return rule.Meta{}, fmt.Errorf("解析 rule.yml：%w", err)
	}
	if p := doc.Validate(); len(p) != 0 {
		return rule.Meta{}, fmt.Errorf("rule.yml：%w", p)
	}
	if len(doc.Rule) == 0 {
		return rule.Meta{}, errors.New("rule.yml 缺少规则主体")
	}
	return doc.Meta, nil
}

// Tests 解析规则包中的测试文件。
func (b Bundle) Tests() (rule.TestFile, error) {
	var tests rule.TestFile
	if err := decode(b.TestsYAML, &tests); err != nil {
		return rule.TestFile{}, fmt.Errorf("解析 test.yml：%w", err)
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
		return "", fmt.Errorf("test.yml 的 ID %q 与 rule.yml 的 ID %q 不一致", tests.ID, meta.ID)
	}
	if strings.TrimSpace(b.Spec) == "" {
		return "", errors.New("spec.md 不能为空")
	}
	return meta.ID, nil
}

// 检查目录及其上级，避免沿链接读写其他位置；允许新建路径尚不存在。
func checkDir(dir string) error {
	if dir == "" {
		return errors.New("目录不能为空")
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
			return fmt.Errorf("%s 不是普通目录", path)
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
			return Bundle{}, fmt.Errorf("%s 不是普通文件", names[i])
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
		return Bundle{}, fmt.Errorf("规则包 ID %q 与预期的 %q 不一致", id, wantID)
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
			return fmt.Errorf("%s：%w", dir, os.ErrExist)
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
			err = errors.Join(err, removeFiles(stage))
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
		return Bundle{}, fmt.Errorf("%s 必须且只能包含 rule.yml、test.yml 和 spec.md", dir)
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
			err = errors.New("原规则包已变更")
		}
	} else if err == nil && len(entries) != 0 {
		err = os.ErrExist
	}
	if err != nil {
		return errors.Join(err, os.Rename(old, dir))
	}
	if next != "" {
		if err := os.Rename(next, dir); err != nil {
			return errors.Join(err, os.Rename(old, dir))
		}
	}
	if err := removeFiles(old); err != nil {
		// 清理可能已部分完成，只补回已移除的文件。
		if b != (Bundle{}) {
			err = errors.Join(err, b.write(old, true))
		}
		if next != "" {
			if undo := os.Rename(dir, next); undo != nil {
				return errors.Join(err, undo)
			}
		}
		return errors.Join(err, os.Rename(old, dir))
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
