// Package home 解析 VicRuleForge 的全局数据目录，草稿、运行记录和配置都放在这里。
package home

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const EnvHome = "VICRULEFORGE_HOME"

// Layout 区分程序安装位置和本次使用的数据目录。LegacyDir 仅提示旧数据，不迁移文件。
type Layout struct {
	Dir, InstallDir, LegacyDir, Notice string
	noticeID                           string
}

func (layout *Layout) setNotice(id string) {
	layout.noticeID = id
	layout.Notice = layout.LocalizedNotice(i18n.Locale{})
}

// LocalizedNotice 返回本次执行语言下的提示；Notice 保留默认英文文案。
func (layout Layout) LocalizedNotice(l i18n.Locale) string {
	if layout.noticeID == "" {
		return layout.Notice
	}
	return l.T(layout.noticeID)
}

// Dir 只返回 Resolve 选定的数据目录。
func Dir(getenv func(string) string) (string, error) {
	layout, err := Resolve(getenv)
	return layout.Dir, err
}

// Resolve 优先使用 VICRULEFORGE_HOME，否则按安装位置选择数据目录。
func Resolve(getenv func(string) string) (Layout, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	return resolve(getenv, exe, os.UserConfigDir, writable)
}

func resolve(getenv func(string) string, exe string, userConfigDir func() (string, error), canWrite func(string) bool) (Layout, error) {
	var layout Layout
	if exe != "" {
		layout.InstallDir = filepath.Dir(exe)
	}
	if d := getenv(EnvHome); d != "" {
		layout.Dir = d
		return layout, nil
	}
	base, err := userConfigDir()
	switch {
	case layout.InstallDir == "":
		layout.setNotice("home.executable_missing")
	case sharedInstall(layout.InstallDir, getenv):
		layout.setNotice("home.shared_install")
	case !canWrite(layout.InstallDir):
		layout.setNotice("home.read_only")
	default:
		layout.Dir = layout.InstallDir
		if err == nil {
			old := filepath.Join(base, "vicruleforge")
			if hasLegacyData(old) && !sameDir(old, layout.Dir) {
				layout.LegacyDir = old
				layout.setNotice("home.legacy_data")
			}
		}
		return layout, nil
	}
	if err != nil {
		return Layout{}, i18n.Wrap(err, "home.config_missing", i18n.Data{"Env": EnvHome})
	}
	layout.Dir = filepath.Join(base, "vicruleforge")
	return layout, nil
}

// 只识别已知的共享路径，不能仅凭目录名 bin 排除开发构建。
func sharedInstall(dir string, getenv func(string) string) bool {
	home := getenv("HOME")
	bins := []string{getenv("GOBIN")}
	roots := []string{"/bin", "/sbin", "/usr", "/opt", "/snap", "/nix/store", "/Applications", "/Library", "/System"}
	if runtime.GOOS == "windows" {
		home = getenv("USERPROFILE")
		volume := filepath.VolumeName(dir)
		roots = []string{
			volume + `\Windows`, volume + `\Program Files`, volume + `\Program Files (x86)`, volume + `\ProgramData`,
			getenv("SystemRoot"), getenv("ProgramFiles"), getenv("ProgramFiles(x86)"),
			getenv("ProgramW6432"), getenv("ProgramData"),
		}
		local := getenv("LOCALAPPDATA")
		bins = append(bins, volume+`\bin`, filepath.Join(home, `scoop\shims`),
			filepath.Join(local, `Microsoft\WinGet\Links`), filepath.Join(local, `Microsoft\WindowsApps`))
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}

	if home != "" {
		bins = append(bins, filepath.Join(home, "bin"),
			filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"))
	}
	for _, path := range filepath.SplitList(getenv("GOPATH")) {
		if path != "" {
			bins = append(bins, filepath.Join(path, "bin"))
		}
	}
	for _, bin := range bins {
		if rel, err := filepath.Rel(bin, dir); err == nil && rel == "." {
			return true
		}
	}
	return false
}

func sameDir(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

func hasLegacyData(dir string) bool {
	if info, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil && info.Mode().IsRegular() {
		return true
	}
	for _, name := range []string{"drafts", "runs"} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		// 旧日志可能很多，判断非空只需读取一个条目。
		names, _ := f.Readdirnames(1)
		f.Close()
		if len(names) > 0 {
			return true
		}
	}
	return false
}

// 直接验证当前用户的写权限，避免只看权限位而忽略 Windows ACL。
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".vicruleforge-probe-*")
	if err != nil {
		return false
	}
	closeErr := f.Close()
	return os.Remove(f.Name()) == nil && closeErr == nil
}
