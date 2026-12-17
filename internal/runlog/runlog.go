// Package runlog 把一次运行的完整记录写到磁盘，供排查和构建评测集使用。
package runlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

// Log 是一次运行的记录目录，Record 按调用顺序编号。
type Log struct {
	dir string
	mu  sync.Mutex
	seq int
}

// Create 在 base 下新建以时间命名的目录；重名时追加 -2、-3。
func Create(base string, now time.Time) (*Log, error) {
	return create(base, now.Format("20060102-150405"))
}

// CreateFor 将同一规则的生成、用例建议和迭代记录分组。
func CreateFor(base, id, action string, now time.Time) (*Log, error) {
	if !rule.ValidID(id) || !rule.ValidID(action) {
		return nil, i18n.NewError("runlog.invalid_name", i18n.Data{"ID": id, "Action": action})
	}
	return create(filepath.Join(base, id), now.Format("20060102-150405")+"-"+action)
}

func create(base, name string) (*Log, error) {
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, i18n.Wrap(err, "runlog.create_dir")
	}
	for i := 1; ; i++ {
		dir := filepath.Join(base, name)
		if i > 1 {
			dir += fmt.Sprintf("-%d", i)
		}
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return &Log{dir: dir}, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, i18n.Wrap(err, "runlog.create_dir")
		}
	}
}

// Dir 返回记录目录；l 为 nil 时返回空字符串。
func (l *Log) Dir() string {
	if l == nil {
		return ""
	}
	return l.dir
}

// Record 把 v 以 JSON 写成 <序号>-<kind>.json。
func (l *Log) Record(kind string, v any) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	l.seq++
	n := l.seq
	l.mu.Unlock()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.dir, fmt.Sprintf("%03d-%s.json", n, kind)), data, 0o600)
}
