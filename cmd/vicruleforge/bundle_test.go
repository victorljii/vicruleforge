package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

const exampleSpec = "## Specification\n\n原始规范\n"

func makeExample(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "example")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"rule.yml": "id: example\nlanguage: go\nseverity: warning\nmessage: 不要调用 x\nrule:\n  pattern: x()\n",
		"test.yml": "id: example\ninvalid:\n  - |\n    package p\n    func f(){ x() }\nvalid: []\n",
		"spec.md":  exampleSpec,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestBundleCommandsOffline(t *testing.T) {
	store := tempDrafts(t)
	data := filepath.Dir(store.Dir)
	if err := store.Save(&draft.Draft{ID: "example"}); err != nil {
		t.Fatal(err)
	}
	dir := makeExample(t, filepath.Join(data, "bundles"))
	other := makeExample(t, t.TempDir())
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = old })
	for _, tt := range []struct {
		args string
		code int
		want []string
	}{
		{"info", 0, []string{data, "config.yaml", "bundles", "drafts", "runs", "已有规则：1", "草稿：1"}},
		{"list", 0, []string{"example", "go", "warning"}},
		{"show example", 0, []string{exampleSpec, "x()", dir}},
		{"delete ../example --yes", 1, []string{"规则名"}},
		{"delete example", 1, []string{"--yes"}},
		{"delete example --yes", 0, []string{"已删除", "example"}},
		{"list", 0, []string{"暂无规则"}},
	} {
		var out, errb bytes.Buffer
		code := run(append(strings.Fields(tt.args), "--locale", "zh-CN"), &out, &errb)
		for _, want := range tt.want {
			if code != tt.code || !strings.Contains(out.String()+errb.String(), want) {
				t.Fatalf("%s 退出码 %d：%s%s，缺少 %q", tt.args, code, &out, &errb, want)
			}
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) || !store.Exists("example") {
		t.Fatal("只应删除主规则包")
	}
	if _, err := os.Stat(filepath.Join(other, "spec.md")); err != nil {
		t.Fatal(err)
	}
}

func TestBundleLocaleEnglish(t *testing.T) {
	store := tempDrafts(t)
	dir := makeExample(t, filepath.Join(filepath.Dir(store.Dir), "bundles"))
	before, err := bundle.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		args string
		want []string
	}{
		{"info", []string{"1 rule bundle", "0 unfinished drafts"}},
		{"show example", []string{"Rule bundle:", dir, "原始规范", "不要调用 x"}},
		{"list", []string{"example", "go", "warning", "不要调用 x"}},
	} {
		var out, stderr bytes.Buffer
		code := run(append(strings.Fields(tt.args), "--locale=en"), &out, &stderr)
		for _, want := range tt.want {
			if code != exitOK || !strings.Contains(out.String(), want) || stderr.Len() > 0 {
				t.Fatalf("%s：退出码 %d，缺少 %q：%s %s", tt.args, code, want, &out, &stderr)
			}
		}
	}
	if after, err := bundle.Load(dir); err != nil || before != after {
		t.Fatalf("查看时不应修改已有规则包：%v", err)
	}
}

func TestRejectNestedCopy(t *testing.T) {
	dir := makeExample(t, t.TempDir())
	b, err := bundle.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	zh, _ := i18n.Match("zh-CN")
	err = saveExtraCopy(b, "example", dir, newOptions{output: filepath.Join(dir, "extra")}, &stderr, zh)
	if err == nil || !strings.Contains(zh.Error(err), "额外副本保存失败") || !strings.Contains(err.Error(), "failed to save the extra copy") {
		t.Fatalf("不能在规则包内创建副本：%v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 3 {
		t.Fatalf("主包内有残留：%v %v", entries, err)
	}
}

func TestLegacyConfigFallback(t *testing.T) {
	l := home.Layout{Dir: t.TempDir(), LegacyDir: t.TempDir()}
	portable := filepath.Join(l.Dir, "config.yaml")
	old := filepath.Join(l.LegacyDir, "config.yaml")
	if got := modelFiles(".", l)[1]; got != portable {
		t.Fatalf("旧配置不存在应使用便携路径，实际 %s", got)
	}
	for _, path := range []string{old, portable} {
		if err := os.WriteFile(path, []byte("model: test"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := modelFiles(".", l)[1]; got != path {
			t.Fatalf("全局配置路径 %s，期望 %s", got, path)
		}
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestShowInfoPropagatesStdoutError(t *testing.T) {
	tempDrafts(t)
	var stderr bytes.Buffer
	boom := errors.New("broken pipe")
	if code := run([]string{"info", "--locale=en"}, failingWriter{err: boom}, &stderr); code != exitError || !strings.Contains(stderr.String(), boom.Error()) {
		t.Fatalf("code = %d, stderr = %q", code, &stderr)
	}
}
