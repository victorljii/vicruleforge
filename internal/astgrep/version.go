package astgrep

import (
	"context"
	"strconv"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const MinVersion = "0.51.3"

// ParseVersion 解析 `ast-grep --version` 的输出，例如 "ast-grep 0.51.3"。
func ParseVersion(out string) ([3]int, error) {
	var v [3]int
	f := strings.Fields(out)
	if len(f) < 2 {
		return v, i18n.NewError("astgrep.invalid_version_output", i18n.Data{"Output": strconv.Quote(out)})
	}
	core, _, _ := strings.Cut(f[1], "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, i18n.NewError("astgrep.invalid_version", i18n.Data{"Version": strconv.Quote(f[1])})
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, i18n.NewError("astgrep.invalid_version", i18n.Data{"Version": strconv.Quote(f[1])})
		}
		v[i] = n
	}
	return v, nil
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// CheckVersion 返回版本字符串；低于 MinVersion 时返回错误。
func (r *Runner) CheckVersion(ctx context.Context) (string, error) {
	e, err := r.exec(ctx, "", "--version")
	if err != nil {
		return "", err
	}
	got := strings.TrimSpace(e.Stdout)
	v, err := ParseVersion(got)
	if err != nil {
		return "", err
	}
	min, _ := ParseVersion("ast-grep " + MinVersion)
	if less(v, min) {
		return got, i18n.NewError("astgrep.version_too_old", i18n.Data{"Version": got, "MinVersion": MinVersion})
	}
	return got, nil
}
