package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

func TestExportOffline(t *testing.T) {
	store := tempDrafts(t)
	data := filepath.Dir(store.Dir)
	primary := makeExample(t, bundlesDir(data))
	if err := store.Save(&draft.Draft{ID: "example", Spec: "尚未保存"}); err != nil {
		t.Fatal(err)
	}
	want, err := bundle.Load(primary)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	var out, stderr bytes.Buffer
	if code := run([]string{"export", "example", "--output", ".", "--locale=en"}, &out, &stderr); code != 0 ||
		!strings.Contains(stderr.String(), "example") {
		t.Fatalf("离线导出失败：%d %s", code, &stderr)
	}
	for _, dir := range []string{"example", primary} {
		if got, err := bundle.Load(dir); err != nil || got != want {
			t.Fatalf("%s 的三个文件应与主包一致：%v %+v", dir, err, got)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "runs")); !os.IsNotExist(err) || !store.Exists("example") {
		t.Fatal("导出不应创建运行记录或删除草稿")
	}
}

const projectSpec = "## Purpose\n\nwhy\n\n## Specification\n\nproject\n"

func TestExportProtections(t *testing.T) {
	store := tempDrafts(t)
	root := bundlesDir(filepath.Dir(store.Dir))
	src := makeExample(t, root)
	parent := t.TempDir()
	dst := makeExample(t, parent)
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = old })
	if err := os.WriteFile(filepath.Join(dst, "spec.md"), []byte(projectSpec), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(code int, want string, args ...string) {
		t.Helper()
		var out, stderr bytes.Buffer
		got := run(append([]string{"--locale=en", "export"}, args...), &out, &stderr)
		if got != code || !strings.Contains(stderr.String(), want) {
			t.Fatalf("export %v：%d %s", args, got, &stderr)
		}
	}
	check(1, "--output", "example")
	check(1, "rule name", "./example", "-o", parent)
	check(1, "Failed to read", "missing", "-o", parent)
	check(1, "--overwrite", "example", "-o", parent)
	check(1, "", "example", "-o", src, "--overwrite")
	check(0, "Skipping", "example", "-o", root, "--overwrite")
	if err := os.WriteFile(filepath.Join(dst, "notes.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(1, "", "example", "-o", parent, "--overwrite")
	if got, err := bundle.Load(dst); err != nil || got.Spec != projectSpec {
		t.Fatalf("拒绝覆盖时副本应保持不变：%v %+v", err, got)
	}
}

func TestExportConfirmation(t *testing.T) {
	store := tempDrafts(t)
	makeExample(t, bundlesDir(filepath.Dir(store.Dir)))
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return true }
	t.Cleanup(func() { stdinIsTerminal = old })
	for _, tc := range []struct{ key, want string }{{"\r", projectSpec}, {"\x03", projectSpec}, {"2", exampleSpec}} {
		parent := t.TempDir()
		dst := makeExample(t, parent)
		if err := os.WriteFile(filepath.Join(dst, "spec.md"), []byte(projectSpec), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		cmd := newRootCmd(&out, &stderr)
		cmd.SetIn(strings.NewReader(tc.key))
		cmd.SetArgs([]string{"export", "example", "-o", parent})
		l, _ := i18n.Match("zh-CN")
		if err := cmd.ExecuteContext(i18n.With(t.Context(), l)); err != nil || !strings.Contains(stderr.String(), "是否覆盖") {
			t.Fatalf("缺少单独确认：%v %s", err, &stderr)
		}
		if got, err := bundle.Load(dst); err != nil || got.Spec != tc.want {
			t.Fatalf("按键 %q：%v %+v", tc.key, err, got)
		}
	}
}
