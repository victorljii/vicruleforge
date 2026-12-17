package stages_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func newSession(t *testing.T, body string) *stages.Session {
	t.Helper()
	s := &stages.Session{
		Meta:     rule.Meta{ID: "t", Language: "go", Severity: "warning", Message: "m"},
		RuleBody: body,
		WorkDir:  t.TempDir(),
	}
	s.AddCase(stages.OriginUser, stages.ExpectInvalid, "package p\n")
	s.AddCase(stages.OriginUser, stages.ExpectValid, "package p\n")
	return s
}

func TestVerifyClassifiesFailures(t *testing.T) {
	file := filepath.Join("somewhere", "cases", "user-valid-1.go")
	ag := &fakeAstGrep{matches: []astgrep.Match{{File: file}, {File: file}}}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	s := newSession(t, "rule:\n  kind: defer_statement\n")
	a, err := stages.Verify(context.Background(), d, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []stages.Failure{
		{Case: "user-invalid-1", Kind: stages.Missing},
		{Case: "user-valid-1", Kind: stages.Noisy, Hits: 2},
	}
	if a.Passed() || len(a.Failures) != 2 || a.Failures[0] != want[0] || a.Failures[1] != want[1] {
		t.Fatalf("failures = %+v", a.Failures)
	}
	if len(s.Attempts) != 1 || !strings.Contains(s.Attempts[0].RuleYAML, "id: t") {
		t.Fatalf("attempts = %+v", s.Attempts)
	}
}

func TestVerifyReportsAssembleProblemsWithoutScanning(t *testing.T) {
	ag := &fakeAstGrep{}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	a, err := stages.Verify(context.Background(), d, newSession(t, "fix: x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Passed() || len(a.Problems) == 0 || ag.scans != 0 {
		t.Fatalf("attempt = %+v, scans = %d", a, ag.scans)
	}
}

func TestVerifyTurnsRuleErrorIntoProblem(t *testing.T) {
	ag := &fakeAstGrep{err: &astgrep.RuleError{Message: "Kind `x` is invalid."}}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	zh, _ := i18n.Match("zh-CN")
	a, err := stages.Verify(i18n.With(t.Context(), zh), d, newSession(t, "rule:\n  kind: x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Problems) != 1 || !strings.Contains(a.Problems[0], "Kind `x` is invalid.") || a.Problems[0] != zh.Error(ag.err) {
		t.Fatalf("problems = %v", a.Problems)
	}
}
