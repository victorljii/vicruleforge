package astgrep

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// DumpAST 返回 code 的语法树，只含具名节点。
func (r *Runner) DumpAST(ctx context.Context, langID, code string) (string, error) {
	empty, err := os.MkdirTemp("", "vicruleforge-empty-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败：%w", err)
	}
	defer os.RemoveAll(empty)
	args := []string{"run", "--lang", langID, "--debug-query=ast", "--color", "never"}
	args = append(args, "--pattern", code, empty)
	e, err := r.exec(ctx, "", args...)
	if err != nil {
		return "", err
	}
	tree, ok := ExtractDebugTree(e.Stderr)
	// 多个顶层节点时 ast-grep 打印完树会以 8 退出，单个节点且无命中时以 1 退出。
	if !ok || (e.ExitCode != 0 && e.ExitCode != 1 && e.ExitCode != 8) {
		return "", &ToolError{Op: "导出语法树", Exec: e}
	}
	return tree, nil
}

// ExtractDebugTree 从 --debug-query 的 stderr 里截出语法树部分。
func ExtractDebugTree(stderr string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "Debug AST:") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	var b strings.Builder
	for _, l := range lines[start:] {
		if l == "" || strings.HasPrefix(l, "Error:") {
			break
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String(), b.Len() > 0
}
