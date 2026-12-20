package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/i18n"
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
	for tag, want := range map[string]string{"en": "No drafts", "zh-CN": "暂无草稿"} {
		var out, stderr bytes.Buffer
		if run([]string{"draft", "list", "--locale", tag}, &out, &stderr) != 0 || !strings.Contains(out.String(), want) {
			t.Fatal(out.String(), stderr.String())
		}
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
		args := append([]string{"--locale", "zh-CN", "draft", "delete"}, tt.args...)
		if run(args, &out, &stderr) != 1 || !strings.Contains(stderr.String(), tt.want) || !store.Exists("drop") {
			t.Fatalf("%v：%s %s", args, out.String(), stderr.String())
		}
	}
	if err := os.WriteFile(store.Path("drop"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if run([]string{"draft", "delete", "drop", "--yes", "--locale=en"}, &out, &stderr) != 0 ||
		store.Exists("drop") || !store.Exists("keep") || !strings.Contains(out.String(), "Deleted draft drop") {
		t.Fatal(out.String(), stderr.String())
	}
}

func TestDraftDeleteConfirmation(t *testing.T) {
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return true }
	t.Cleanup(func() { stdinIsTerminal = old })
	for _, tt := range []struct {
		key, tag, prompt string
		keep             bool
	}{
		{"\r", "en", "Delete draft example?", true},
		{"\x03", "zh-CN", "确认删除草稿 example？", true},
		{"2", "zh-CN", "确认删除草稿 example？", false},
	} {
		store := tempDrafts(t)
		if err := store.Save(&draft.Draft{ID: "example"}); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		cmd := newRootCmd(&out, &stderr)
		cmd.SetIn(strings.NewReader(tt.key))
		cmd.SetArgs([]string{"draft", "delete", "example"})
		l, _ := i18n.Match(tt.tag)
		if err := cmd.ExecuteContext(i18n.With(t.Context(), l)); err != nil || store.Exists("example") != tt.keep || !strings.Contains(stderr.String(), tt.prompt) {
			t.Fatalf("按键 %q：%v，%s %s", tt.key, err, out.String(), stderr.String())
		}
	}
}

func TestDraftList(t *testing.T) {
	store := tempDrafts(t)
	for id, body := range map[string]string{
		"older":  `{"id":"older","updated_at":"2026-12-14T12:00:00Z"}`,
		"recent": `{"id":"recent","language":"java","updated_at":"2026-12-15T12:00:00Z","cases":[{"expect":"invalid"},{"expect":"invalid"},{"expect":"valid"}]}`,
		"same":   `{"id":"same","language":"kotlin","updated_at":"2026-12-15T12:00:00Z","revision":{"dir":"bundles/same","primary":true}}`,
		"legacy": `{"id":"legacy","language":"go","updated_at":"2026-12-15T11:00:00Z","revision":{"dir":"external"}}`,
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
	if run([]string{"draft", "list", "--locale", "zh-CN"}, &out, &stderr) != 0 || stderr.Len() != 0 {
		t.Fatal(out.String(), stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := []string{"规则名 语言 违规 合规 更新时间", "recent java 2 1 2026-12-15", "same kotlin 0 0", "legacy go 0 0", "older go 0 0", "broken 已损坏"}
	if len(lines) != len(want) || !strings.Contains(lines[2], "refine") || !strings.Contains(lines[1], "new") ||
		!strings.Contains(lines[3], "外部") || strings.Contains(lines[3], "refine") {
		t.Fatal(out.String())
	}
	for i, prefix := range want {
		if !strings.HasPrefix(strings.Join(strings.Fields(lines[i]), " "), prefix) {
			t.Errorf("第 %d 行 %q，预期以 %q 开头", i+1, lines[i], prefix)
		}
	}
	out.Reset()
	if run([]string{"draft", "list", "--locale", "en"}, &out, &stderr) != 0 ||
		!strings.Contains(strings.Join(strings.Fields(out.String()), " "), "Rule Language Invalid Valid Updated Resume") ||
		!strings.Contains(out.String(), "Corrupt") || !strings.Contains(out.String(), "external") {
		t.Fatalf("英文草稿列表：%s %s", &out, &stderr)
	}
	if b, err := os.ReadFile(store.Path("broken")); err != nil || string(b) != "{" {
		t.Fatalf("查看列表不应修改损坏的草稿：%q, %v", b, err)
	}
}
