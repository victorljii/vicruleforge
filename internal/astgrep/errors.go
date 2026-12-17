package astgrep

import (
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// 保留公开字段 ToolError.Op 的原值，仅在展示时选择对应的完整诊断。
const (
	opScan = "扫描"
	opDump = "导出语法树"
)

// ToolError 表示 ast-grep 运行起来了但报告了意料之外的错误。
type ToolError struct {
	Op   string
	Exec Exec
}

func (e *ToolError) Error() string { return e.Localize(i18n.Locale{}) }

func (e *ToolError) Localize(l i18n.Locale) string {
	data := i18n.Data{"Code": e.Exec.ExitCode, "Detail": strings.TrimSpace(e.Exec.Stderr)}
	switch e.Op {
	case opScan:
		return l.T("astgrep.scan_failed", data)
	case opDump:
		return l.T("astgrep.dump_failed", data)
	default:
		data["Op"] = e.Op
		return l.T("astgrep.tool_failed", data)
	}
}

// RuleError 表示 ast-grep 拒绝了规则文件本身，例如 YAML 错误或未知的节点类型。
type RuleError struct {
	Message string
}

func (e *RuleError) Error() string { return e.Localize(i18n.Locale{}) }

func (e *RuleError) Localize(l i18n.Locale) string {
	return l.T("astgrep.rule_rejected", i18n.Data{"Message": e.Message})
}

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
