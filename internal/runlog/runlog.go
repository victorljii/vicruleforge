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
)

type Log struct {
	dir string
	mu  sync.Mutex
	seq int
}

// Create 在 root/.vicruleforge/runs/ 下新建以时间命名的目录；重名时追加 -2、-3。
func Create(root string, now time.Time) (*Log, error) {
	base := filepath.Join(root, ".vicruleforge", "runs")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, fmt.Errorf("创建运行记录目录失败：%w", err)
	}
	name := now.Format("20060102-150405")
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
			return nil, fmt.Errorf("创建运行记录目录失败：%w", err)
		}
	}
}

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
