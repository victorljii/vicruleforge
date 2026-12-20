// Package stages 实现流水线的各个阶段。每个阶段只读写 Session。
package stages

import (
	"context"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/rule"
)

type Origin string

const (
	OriginUser     Origin = "user"
	OriginModel    Origin = "model"
	OriginFeedback Origin = "feedback"
)

type Expect string

const (
	ExpectInvalid Expect = "invalid"
	ExpectValid   Expect = "valid"
)

type Case struct {
	Name   string `json:"name"`
	Origin Origin `json:"origin"`
	Expect Expect `json:"expect"`
	Code   string `json:"code"`
	AST    string `json:"ast,omitempty"`
}

type FailureKind string

const (
	Missing FailureKind = "missing"
	Noisy   FailureKind = "noisy"
)

type Failure struct {
	Case string      `json:"case"`
	Kind FailureKind `json:"kind"`
	Hits int         `json:"hits,omitempty"`
}

type Attempt struct {
	RuleBody string    `json:"rule_body"`
	RuleYAML string    `json:"rule_yaml,omitempty"`
	Problems []string  `json:"problems,omitempty"`
	Failures []Failure `json:"failures,omitempty"`
	// Problems 用于日志和修复提示；原始错误供展示时按目标语言重新渲染。
	rejection error
}

func (a *Attempt) Passed() bool { return len(a.Problems) == 0 && len(a.Failures) == 0 }

func (a *Attempt) ProblemSummary(l i18n.Locale) string {
	if a.rejection != nil {
		return l.Error(a.rejection)
	}
	return strings.Join(a.Problems, l.T("stages.problem_separator"))
}

type AstGrep interface {
	DumpAST(ctx context.Context, langID, code string) (string, error)
	ScanRule(ctx context.Context, rulePath string, paths ...string) ([]astgrep.Match, error)
}

type Deps struct {
	LLM     llm.Client
	AstGrep AstGrep
	Lang    lang.Language
}

type Session struct {
	Spec         string
	Purpose      string // 仅提供设计背景，检查范围以 Spec 为准。
	Meta         rule.Meta
	Triage       TriageResult
	Cases        []*Case
	OriginalYAML string // 迭代时元信息未变的原规则，只用于首次校验。
	RuleBody     string
	Rationale    string
	RepairHint   string // 仅用于本次运行最后一次人工引导的修复，不属于规范。
	Attempts     []Attempt
	WorkDir      string
	Warnings     []string
}

// AddCase 追加用例，名字形如 user-invalid-1，同来源同期望的用例依次编号。
func (s *Session) AddCase(origin Origin, expect Expect, code string) *Case {
	n := 1
	for _, c := range s.Cases {
		if c.Origin == origin && c.Expect == expect {
			n++
		}
	}
	name := fmt.Sprintf("%s-%s-%d", origin, expect, n)
	c := &Case{Name: name, Origin: origin, Expect: expect, Code: code}
	s.Cases = append(s.Cases, c)
	return c
}

func (s *Session) Case(name string) *Case {
	for _, c := range s.Cases {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Codes 返回期望为 expect 的用例代码；给了 origins 时只取这些来源。
func (s *Session) Codes(expect Expect, origins ...Origin) []string {
	var out []string
	for _, c := range s.Cases {
		if c.Expect == expect && (len(origins) == 0 || containsOrigin(origins, c.Origin)) {
			out = append(out, c.Code)
		}
	}
	return out
}

func containsOrigin(origins []Origin, o Origin) bool {
	for _, x := range origins {
		if x == o {
			return true
		}
	}
	return false
}

func (s *Session) LastAttempt() *Attempt {
	if len(s.Attempts) == 0 {
		return nil
	}
	return &s.Attempts[len(s.Attempts)-1]
}

func (s *Session) addAttempt(a Attempt) *Attempt {
	s.Attempts = append(s.Attempts, a)
	return s.LastAttempt()
}
