package runlog_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/runlog"
)

var now = time.Date(2026, 12, 7, 12, 15, 0, 0, time.UTC)

func TestCreateDiagnostics(t *testing.T) {
	root := t.TempDir()
	_, err := runlog.CreateFor(root, "bad id", "new", now)
	if err == nil || err.Error() != `invalid run log name: "bad id" / "new"` {
		t.Fatalf("err = %v", err)
	}
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runlog.Create(path, now)
	zh, _ := i18n.Match("zh-CN")
	var cause *os.PathError
	if !errors.As(err, &cause) || err.Error() != "cannot create run log directory: "+cause.Error() ||
		zh.Error(err) != "创建运行记录目录失败："+cause.Error() {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateMakesUniqueDirs(t *testing.T) {
	root := t.TempDir()
	a, err := runlog.Create(root, now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := runlog.Create(root, now)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "20261207-121500")
	if a.Dir() != want || b.Dir() != want+"-2" {
		t.Fatalf("a = %s, b = %s", a.Dir(), b.Dir())
	}
}

func TestRecordWritesNumberedJSON(t *testing.T) {
	l, err := runlog.Create(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Record("input", map[string]string{"spec": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Record("triage", []int{1}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(l.Dir(), "001-input.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil || got["spec"] != "x" {
		t.Fatalf("got %s, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(l.Dir(), "002-triage.json")); err != nil {
		t.Fatal(err)
	}
}

func TestNilLogIsNoop(t *testing.T) {
	var l *runlog.Log
	if l.Dir() != "" || l.Record("x", 1) != nil {
		t.Fatal("nil Log 应当什么都不做")
	}
}
