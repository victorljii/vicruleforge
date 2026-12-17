package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocaleHelp(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("VICRULEFORGE_HOME", t.TempDir())
	t.Setenv("VICRULEFORGE_LOCALE", "")
	for _, tc := range []struct {
		args []string
		want string
		warn bool
	}{
		{[]string{"--help"}, "Compile", false},
		{[]string{"new", "--locale", "zh-CN", "--help"}, "用法：", false},
		{[]string{"--locale=zh", "draft", "list", "--help"}, "用法：", false},
		{[]string{"--locale", "en-US", "help", "new"}, "Usage:", false},
		{[]string{"new", "--spec", "--locale=zh", "--help"}, "Usage:", false},
		{[]string{"new", "--help", "--", "--locale=zh"}, "Usage:", false},
		{[]string{"--locale=zh", "completion", "powershell", "--help"}, "当前会话", false},
		{[]string{"--locale=bad!", "--help"}, "Usage:", true},
		{[]string{"--locale=zh_CN", "--help"}, "Usage:", true},
	} {
		var out, diag bytes.Buffer
		if code := run(tc.args, &out, &diag); code != 0 || !strings.Contains(out.String(), tc.want) || (diag.Len() > 0) != tc.warn {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", tc.args, code, out.String(), diag.String())
		}
	}
}

func TestLocalePreference(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("VICRULEFORGE_HOME", home)
	t.Setenv("VICRULEFORGE_LOCALE", "")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string, args ...string) {
		t.Helper()
		var out, diag bytes.Buffer
		if run(append(args, "--help"), &out, &diag) != 0 || !strings.Contains(out.String(), want) || diag.Len() != 0 {
			t.Fatalf("want %s, got %q %q", want, out.String(), diag.String())
		}
	}
	write(filepath.Join(home, "config.yaml"), "locale: zh-CN\n")
	check("用法：")
	write(".vicruleforge.yaml", "locale: en\n")
	check("Usage:")
	t.Setenv("VICRULEFORGE_LOCALE", "zh")
	check("用法：")
	check("Usage:", "--locale", "en")
	t.Setenv("VICRULEFORGE_LOCALE", "")
	write(".vicruleforge.yaml", "invalid: [")
	check("用法：")
}

func TestLocaleDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"new", "--unknown"}, "未知选项"},
		{[]string{"new", "--spec"}, "需要参数"},
		{[]string{"new", "--max-repair", "x"}, "无效"},
		{[]string{"show"}, "用法："},
		{[]string{"no-such-command"}, "未知命令"},
	} {
		var out, diag bytes.Buffer
		code := run(append([]string{"--locale=zh-CN"}, tc.args...), &out, &diag)
		if code != exitError || out.Len() != 0 || !strings.Contains(diag.String(), tc.want) {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", tc.args, code, out.String(), diag.String())
		}
	}
}

func TestLocaleAfterUnknownFlag(t *testing.T) {
	t.Setenv("VICRULEFORGE_LOCALE", "en")
	var out, diag bytes.Buffer
	args := []string{"new", "--unknown", "--locale", "zh-CN"}
	if run(args, &out, &diag) != exitError || !strings.Contains(diag.String(), "未知选项：--unknown") {
		t.Fatalf("expected localized rejection, got %q", diag.String())
	}
}

func TestLocaleParallelCommands(t *testing.T) {
	for _, tc := range []struct{ tag, want, reject string }{
		{"zh-CN", "用法：", "Usage:"},
		{"en", "Usage:", "用法："},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()
			var out, diag bytes.Buffer
			args := []string{"--locale", tc.tag, "draft", "delete", "--help"}
			if run(args, &out, &diag) != 0 || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), tc.reject) {
				t.Fatal(out.String(), diag.String())
			}
		})
	}
}
