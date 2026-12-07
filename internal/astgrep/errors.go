package astgrep

import (
	"fmt"
	"strings"
)

// ToolError 表示 ast-grep 运行起来了但报告了意料之外的错误。
type ToolError struct {
	Op   string
	Exec Exec
}

func (e *ToolError) Error() string {
	msg := strings.TrimSpace(e.Exec.Stderr)
	return fmt.Sprintf("%s：ast-grep 退出码 %d：%s", e.Op, e.Exec.ExitCode, msg)
}

// RuleError 表示 ast-grep 拒绝了规则文件本身，例如 YAML 错误或未知的节点类型。
type RuleError struct {
	Message string
}

func (e *RuleError) Error() string { return "ast-grep 拒绝了这条规则：" + e.Message }

func ruleErrorDetail(stderr string) string {
	var parts []string
	for _, l := range strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n") {
		if i := strings.Index(l, "╰▻"); i >= 0 {
			parts = append(parts, strings.TrimSpace(l[i+len("╰▻"):]))
		}
	}
	if len(parts) == 0 {
		return strings.TrimSpace(stderr)
	}
	return strings.Join(parts, " / ")
}
