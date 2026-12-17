package astgrep

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Match 是一条命中。Line 和 Column 从 0 开始。
type Match struct {
	File      string
	Text      string
	RuleID    string
	Line      int
	Column    int
	StartByte int
	EndByte   int
}

type rawMatch struct {
	Text   string `json:"text"`
	File   string `json:"file"`
	RuleID string `json:"ruleId"`
	Range  struct {
		ByteOffset struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"byteOffset"`
		Start struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
	} `json:"range"`
}

// ParseStream 解析 --json=stream 的输出，每行一个 JSON 对象。
func ParseStream(r io.Reader) ([]Match, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var ms []Match
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var m rawMatch
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, i18n.Wrap(err, "astgrep.parse_output")
		}
		ms = append(ms, Match{
			File: m.File, Text: m.Text, RuleID: m.RuleID,
			Line: m.Range.Start.Line, Column: m.Range.Start.Column,
			StartByte: m.Range.ByteOffset.Start, EndByte: m.Range.ByteOffset.End,
		})
	}
	return ms, sc.Err()
}

// ScanRule 用单条规则扫描 paths。规则本身不合法时返回 *RuleError。
func (r *Runner) ScanRule(ctx context.Context, rulePath string, paths ...string) ([]Match, error) {
	args := append([]string{"scan", "--rule", rulePath, "--json=stream", "--color", "never"}, paths...)
	e, err := r.exec(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	switch {
	case e.ExitCode == 8 && strings.Contains(e.Stderr, "Cannot parse rule"):
		return nil, &RuleError{Message: ruleErrorDetail(e.Stderr)}
	case e.ExitCode == 0, e.ExitCode == 1:
		matches, err := ParseStream(strings.NewReader(e.Stdout))
		if err != nil {
			return nil, err
		}
		if e.ExitCode == 1 && len(matches) == 0 {
			return nil, &ToolError{Op: opScan, Exec: e}
		}
		return matches, nil
	default:
		return nil, &ToolError{Op: opScan, Exec: e}
	}
}
