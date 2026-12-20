package stages

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

// Verify 拼装当前规则并逐条判定用例，把结果追加到 s.Attempts。
// 规则本身有问题时记为 Problems，不返回错误；只有环境问题才返回错误。
func Verify(ctx context.Context, d *Deps, s *Session) (*Attempt, error) {
	a := Attempt{RuleBody: s.RuleBody}
	yml, err := rule.Assemble(s.Meta, s.RuleBody)
	var problems rule.Problems
	if errors.As(err, &problems) {
		a.rejection = problems
		l := i18n.From(ctx)
		for _, problem := range problems {
			a.Problems = append(a.Problems, l.Error(problem))
		}
		return s.addAttempt(a), nil
	}
	if err != nil {
		return nil, err
	}
	// 只改设计目的或补充规范时，直接扫描并保留原文（包括注释和格式）。
	if len(s.Attempts) == 0 && s.OriginalYAML != "" {
		yml = s.OriginalYAML
	}
	a.RuleYAML = yml

	dir := filepath.Join(s.WorkDir, fmt.Sprintf("attempt-%d", len(s.Attempts)+1))
	casesDir := filepath.Join(dir, "cases")
	if err := os.MkdirAll(casesDir, 0o755); err != nil {
		return nil, err
	}
	rulePath := filepath.Join(dir, "rule.yml")
	if err := os.WriteFile(rulePath, []byte(yml), 0o644); err != nil {
		return nil, err
	}
	ext := d.Lang.Extensions()[0]
	for _, c := range s.Cases {
		if err := os.WriteFile(filepath.Join(casesDir, c.Name+ext), []byte(c.Code), 0o644); err != nil {
			return nil, err
		}
	}

	matches, err := d.AstGrep.ScanRule(ctx, rulePath, casesDir)
	var ruleErr *astgrep.RuleError
	if errors.As(err, &ruleErr) {
		a.rejection = ruleErr
		a.Problems = []string{i18n.From(ctx).Error(ruleErr)}
		return s.addAttempt(a), nil
	}
	if err != nil {
		return nil, err
	}
	hits := map[string]int{}
	for _, m := range matches {
		hits[strings.TrimSuffix(filepath.Base(m.File), ext)]++
	}
	for _, c := range s.Cases {
		h := hits[c.Name]
		switch {
		case c.Expect == ExpectInvalid && h == 0:
			a.Failures = append(a.Failures, Failure{Case: c.Name, Kind: Missing})
		case c.Expect == ExpectValid && h > 0:
			a.Failures = append(a.Failures, Failure{Case: c.Name, Kind: Noisy, Hits: h})
		}
	}
	return s.addAttempt(a), nil
}
