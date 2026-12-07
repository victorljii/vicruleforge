// Package astgrep 封装 ast-grep 命令行。参数和输出格式以 MinVersion 的行为为准。
package astgrep

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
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
	if p := os.Getenv(EnvBin); p != "" {
		resolved, err := exec.LookPath(p)
		if err != nil {
			return nil, fmt.Errorf("无法解析环境变量 %s 指定的 ast-grep %q：%w", EnvBin, p, err)
		}
		if isShim(resolved) {
			return nil, fmt.Errorf(
				"找到的 ast-grep 是 %s 包装脚本，多行参数会被破坏："+
					"请把环境变量 VICRULEFORGE_ASTGREP 指向原生的 ast-grep.exe",
				resolved,
			)
		}
		return &Runner{Bin: resolved}, nil
	}
	p, err := exec.LookPath("ast-grep")
	if err != nil {
		return nil, fmt.Errorf("找不到 ast-grep：请安装 %s 或更高版本，或用环境变量 %s 指定路径", MinVersion, EnvBin)
	}
	if isShim(p) {
		return nil, fmt.Errorf(
			"找到的 ast-grep 是 %s 包装脚本，多行参数会被破坏："+
				"请把环境变量 VICRULEFORGE_ASTGREP 指向原生的 ast-grep.exe",
			p,
		)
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
		return e, fmt.Errorf("运行 ast-grep 失败：%w", err)
	}
	return e, nil
}
