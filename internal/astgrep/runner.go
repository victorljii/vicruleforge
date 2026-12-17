// Package astgrep 封装 ast-grep 命令行。参数和输出格式以 MinVersion 的行为为准。
package astgrep

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const EnvBin = "VICRULEFORGE_ASTGREP"

// Exec 是一次 ast-grep 调用的完整记录。
type Exec struct {
	Args     []string      `json:"args"`
	Dir      string        `json:"dir,omitempty"`
	ExitCode int           `json:"exit_code"`
	Stdout   string        `json:"stdout"`
	Stderr   string        `json:"stderr"`
	Duration time.Duration `json:"duration_ns"`
}

type Runner struct {
	Bin string
	// OnExec 在每次调用结束后收到完整记录，可为 nil。
	OnExec func(Exec)
}

func Find() (*Runner, error) {
	configured := os.Getenv(EnvBin)
	bin := configured
	if bin == "" {
		bin = "ast-grep"
	}
	p, err := exec.LookPath(bin)
	if err != nil {
		if configured != "" {
			return nil, i18n.Wrap(err, "astgrep.resolve_binary", i18n.Data{"Env": EnvBin, "Path": strconv.Quote(configured)})
		}
		return nil, i18n.NewError("astgrep.not_found", i18n.Data{"MinVersion": MinVersion, "Env": EnvBin})
	}
	if isShim(p) {
		return nil, i18n.NewError("astgrep.wrapper_script", i18n.Data{"Path": p, "Env": EnvBin})
	}
	return &Runner{Bin: p}, nil
}

func isShim(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".cmd" || ext == ".bat"
}

func (r *Runner) exec(ctx context.Context, dir string, args ...string) (Exec, error) {
	cmd := exec.CommandContext(ctx, r.Bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	e := Exec{Args: args, Dir: dir, Stdout: stdout.String(), Stderr: stderr.String()}
	e.Duration = time.Since(start)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		e.ExitCode = exitErr.ExitCode()
		err = nil
	default:
		e.ExitCode = -1
	}
	if r.OnExec != nil {
		r.OnExec(e)
	}
	if ctx.Err() != nil {
		return e, ctx.Err()
	}
	if err != nil {
		return e, i18n.Wrap(err, "astgrep.run")
	}
	return e, nil
}
