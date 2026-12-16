package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/home"
)

func tempDrafts(t *testing.T) draft.Store {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(home.EnvHome, dir)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("VICRULEFORGE_ASTGREP", filepath.Join(dir, "missing"))
	return draft.Store{Dir: filepath.Join(dir, "drafts")}
}

func TestDraftListEmpty(t *testing.T) {
	tempDrafts(t)
	var out, stderr bytes.Buffer
	if run([]string{"draft", "list"}, &out, &stderr) != 0 || !strings.Contains(out.String(), "暂无草稿") {
		t.Fatal(out.String(), stderr.String())
	}
}

func TestDraftDelete(t *testing.T) {
	store := tempDrafts(t)
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = old })
	for _, id := range []string{"keep", "drop"} {
		if err := store.Save(&draft.Draft{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"drop"}, "--yes"},
		{[]string{"../drop", "--yes"}, "规则名"},
		{[]string{"missing", "--yes"}, "草稿不存在"},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"draft", "delete"}, tt.args...)
		if run(args, &out, &stderr) != 1 || !strings.Contains(stderr.String(), tt.want) || !store.Exists("drop") {
			t.Fatalf("%v：%s %s", args, out.String(), stderr.String())
		}
	}
	if err := os.WriteFile(store.Path("drop"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if run([]string{"draft", "delete", "drop", "--yes"}, &out, &stderr) != 0 ||
		store.Exists("drop") || !store.Exists("keep") || !strings.Contains(out.String(), "drop") {
		t.Fatal(out.String(), stderr.String())
	}
}

func TestDraftDeleteConfirmation(t *testing.T) {
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return true }
	t.Cleanup(func() { stdinIsTerminal = old })
	for _, tt := range []struct {
		key  string
		keep bool
	}{{"\r", true}, {"\x03", true}, {"2", false}} {
		store := tempDrafts(t)
		if err := store.Save(&draft.Draft{ID: "example"}); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		cmd := newRootCmd(&out, &stderr)
		cmd.SetIn(strings.NewReader(tt.key))
		cmd.SetArgs([]string{"draft", "delete", "example"})
		if err := cmd.Execute(); err != nil || store.Exists("example") != tt.keep || !strings.Contains(stderr.String(), "example") {
			t.Fatalf("按键 %q：%v，%s %s", tt.key, err, out.String(), stderr.String())
		}
	}
}

func TestDraftList(t *testing.T) {
	store := tempDrafts(t)
	for id, body := range map[string]string{
		"older":  `{"id":"older","updated_at":"2026-12-14T12:00:00Z"}`,
		"recent": `{"id":"recent","language":"java","updated_at":"2026-12-15T12:00:00Z","cases":[{"expect":"invalid"},{"expect":"invalid"},{"expect":"valid"}]}`,
		"same":   `{"id":"same","language":"kotlin","updated_at":"2026-12-15T12:00:00Z","revision":{"dir":"external"}}`,
		"broken": `{`,
		"backup": ``,
	} {
		p := store.Path(id)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if body == "" {
			p += ".bak"
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, stderr bytes.Buffer
	if run([]string{"draft", "list"}, &out, &stderr) != 0 || stderr.Len() != 0 {
		t.Fatal(out.String(), stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := []string{"规则名 语言 违规 合规 更新时间", "recent java 2 1 2026-12-15", "same kotlin 0 0", "older go 0 0", "broken 已损坏"}
	if len(lines) != len(want) || !strings.Contains(lines[2], "refine") || !strings.Contains(lines[1], "new") {
		t.Fatal(out.String())
	}
	for i, prefix := range want {
		if !strings.HasPrefix(strings.Join(strings.Fields(lines[i]), " "), prefix) {
			t.Errorf("第 %d 行 %q，预期以 %q 开头", i+1, lines[i], prefix)
		}
	}
	if b, err := os.ReadFile(store.Path("broken")); err != nil || string(b) != "{" {
		t.Fatalf("查看列表不应修改损坏的草稿：%q, %v", b, err)
	}
}
