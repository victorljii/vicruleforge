package home

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

func TestDirPrefersEnv(t *testing.T) {
	want := t.TempDir()
	getenv := func(k string) string {
		if k == EnvHome {
			return want
		}
		return ""
	}
	got, err := Dir(getenv)
	if err != nil || got != want {
		t.Fatalf("got %q, err %v", got, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	layout, err := Resolve(getenv)
	if err != nil || layout != (Layout{Dir: want, InstallDir: filepath.Dir(exe)}) {
		t.Fatalf("got %+v, err %v", layout, err)
	}
}

func TestPortableLayout(t *testing.T) {
	for _, data := range []string{"", "other.txt", "config.yaml", "drafts/demo/draft.json", "runs/123/result.json"} {
		t.Run(data, func(t *testing.T) {
			base, install := t.TempDir(), filepath.Join(t.TempDir(), "bin")
			if err := os.Mkdir(install, 0700); err != nil {
				t.Fatal(err)
			}
			old := filepath.Join(base, "vicruleforge")
			if err := os.MkdirAll(filepath.Join(old, "drafts"), 0700); err != nil {
				t.Fatal(err)
			}
			if data != "" {
				path := filepath.Join(old, data)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := resolve(emptyEnv, filepath.Join(install, "vicruleforge"), configDir(base), writable)
			if err != nil || got.Dir != install || got.InstallDir != install {
				t.Fatalf("got %+v, err %v", got, err)
			}
			if data == "" || data == "other.txt" {
				if got.LegacyDir != "" || got.Notice != "" {
					t.Fatalf("不应提示旧数据：%+v", got)
				}
			} else if got.LegacyDir != old || !strings.Contains(got.Notice, "Legacy data") {
				t.Fatalf("未提示旧数据：%+v", got)
			}
			if entries, err := os.ReadDir(install); err != nil || len(entries) != 0 {
				t.Fatalf("安装目录不应有复制或探测残留：%v, %v", entries, err)
			}
			if data != "" {
				if b, err := os.ReadFile(filepath.Join(old, data)); err != nil || string(b) != "old" {
					t.Fatalf("原文件已改变：%q, %v", b, err)
				}
			}
		})
	}
}

func emptyEnv(string) string { return "" }

func configDir(base string) func() (string, error) {
	return func() (string, error) { return base, nil }
}

func TestNoLegacyWhenInstallIsUserDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "vicruleforge")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := resolve(emptyEnv, filepath.Join(dir, "app"), configDir(base), writable)
	if err != nil || got != (Layout{Dir: dir, InstallDir: dir}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestFallbackToUserConfig(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "config")
	env := map[string]string{
		"HOME":         root,
		"USERPROFILE":  root,
		"ProgramFiles": filepath.Join(root, "Programs"),
		"LOCALAPPDATA": filepath.Join(root, "Local"),
		"GOBIN":        filepath.Join(root, "custom"),
		"GOPATH":       filepath.Join(root, "work") + string(os.PathListSeparator) + filepath.Join(root, "work2"),
	}
	getenv := func(k string) string { return env[k] }
	dirs := []string{"bin", ".local/bin", "go/bin", "custom", "work/bin", "work2/bin", "readonly"}
	if runtime.GOOS == "windows" {
		dirs = append(dirs, "programs/VicRuleForge", `C:\Windows\System32`, `C:\Program Files (x86)\VicRuleForge`,
			`C:\bin`, `Local\Microsoft\WinGet\Links`, `Local\Microsoft\WindowsApps`, `scoop\shims`)
	} else {
		dirs = append(dirs, "/bin", "/usr/local/bin", "/opt/vicruleforge", "/Applications/VicRuleForge.app/Contents/MacOS")
	}
	if sharedInstall(filepath.Join(root, "Programs-dev", "bin"), getenv) {
		t.Fatal("目录名前缀相同不表示它位于系统目录内")
	}
	for _, name := range dirs {
		t.Run(name, func(t *testing.T) {
			dir := name
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(root, name)
			}
			probe := func(path string) bool {
				if name != "readonly" || path != dir {
					t.Fatalf("不应探测共享目录：%q", path)
				}
				return false
			}
			got, err := resolve(getenv, filepath.Join(dir, "app"), configDir(base), probe)
			if err != nil || got.Dir != filepath.Join(base, "vicruleforge") || got.InstallDir != dir || got.LegacyDir != "" || !strings.Contains(got.Notice, "user configuration directory") {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
}

func TestUserConfigOnlyRequiredForFallback(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "app")
	missing := errors.New("no user config")
	config := func() (string, error) { return "", missing }
	got, err := resolve(emptyEnv, exe, config, writable)
	if err != nil || got != (Layout{Dir: dir, InstallDir: dir}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if _, err := resolve(emptyEnv, exe, config, func(string) bool { return false }); !errors.Is(err, missing) || !strings.Contains(err.Error(), EnvHome) {
		t.Fatalf("got err %v", err)
	}
	override := filepath.Join(dir, "override")
	got, err = resolve(func(string) string { return override }, exe, nil, nil)
	if err != nil || got != (Layout{Dir: override, InstallDir: dir}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestMissingExecutableDoesNotProbeWorkingDir(t *testing.T) {
	base := t.TempDir()
	got, err := resolve(emptyEnv, "", configDir(base), nil)
	if err != nil || got.Dir != filepath.Join(base, "vicruleforge") || got.InstallDir != "" || got.Notice != "Cannot locate the executable. Using the user configuration directory." {
		t.Fatalf("got %+v, err %v", got, err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got.LocalizedNotice(zh) != "无法定位程序，已回退到用户配置目录。" || got.LocalizedNotice(i18n.Locale{}) != got.Notice {
		t.Fatalf("Chinese notice = %q, English notice = %q", got.LocalizedNotice(zh), got.Notice)
	}
	if notice := (Layout{Notice: "custom"}).LocalizedNotice(zh); notice != "custom" {
		t.Fatalf("custom notice = %q", notice)
	}
}
