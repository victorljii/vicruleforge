package astgrep_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
)

const loopRule = `id: no-defer-in-loop
language: go
severity: warning
message: m
rule:
  kind: defer_statement
  inside:
    kind: for_statement
    stopBy:
      kind: func_literal
`

const deferInLoop = "package p\n\nfunc f() {\n\tfor {\n\t\tdefer x()\n\t}\n}\n"

const deferInClosure = "package p\n\nfunc f() {\n\tfor {\n\t\tfunc() { defer x() }()\n\t}\n}\n"

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDumpAST(t *testing.T) {
	r := astgreptest.Runner(t)
	ctx := context.Background()
	tree, err := r.DumpAST(ctx, "go", deferInLoop)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"function_declaration", "for_statement", "defer_statement"} {
		if !strings.Contains(tree, kind) {
			t.Errorf("多节点语法树里缺少 %s：\n%s", kind, tree)
		}
	}
	tree, err = r.DumpAST(ctx, "go", "for {\n\tdefer x()\n}")
	if err != nil || !strings.Contains(tree, "for_statement") {
		t.Fatalf("单节点语法树 = %q, %v", tree, err)
	}
}

func TestScanRule(t *testing.T) {
	r := astgreptest.Runner(t)
	dir := t.TempDir()
	rulePath := filepath.Join(dir, "rule.yml")
	write(t, rulePath, loopRule)
	write(t, filepath.Join(dir, "cases", "a.go"), deferInLoop)
	write(t, filepath.Join(dir, "cases", "b.go"), deferInClosure)
	ms, err := r.ScanRule(context.Background(), rulePath, filepath.Join(dir, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || filepath.Base(ms[0].File) != "a.go" || ms[0].Line != 4 {
		t.Fatalf("got %+v", ms)
	}
}

func TestScanRuleWithErrorSeverity(t *testing.T) {
	r := astgreptest.Runner(t)
	dir := t.TempDir()
	rulePath := filepath.Join(dir, "rule.yml")
	rule := strings.Replace(loopRule, "severity: warning", "severity: error", 1)
	write(t, rulePath, rule)
	write(t, filepath.Join(dir, "cases", "a.go"), deferInLoop)
	write(t, filepath.Join(dir, "cases", "b.go"), deferInClosure)
	ms, err := r.ScanRule(context.Background(), rulePath, filepath.Join(dir, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || filepath.Base(ms[0].File) != "a.go" {
		t.Fatalf("got %+v", ms)
	}
}

func TestScanRuleRejectsBadKind(t *testing.T) {
	r := astgreptest.Runner(t)
	dir := t.TempDir()
	rulePath := filepath.Join(dir, "rule.yml")
	write(t, rulePath, strings.Replace(loopRule, "kind: defer_statement", "kind: defer_stmt", 1))
	write(t, filepath.Join(dir, "a.go"), deferInLoop)
	_, err := r.ScanRule(context.Background(), rulePath, dir)
	var re *astgrep.RuleError
	if !errors.As(err, &re) || !strings.Contains(re.Message, "defer_stmt") {
		t.Fatalf("err = %v", err)
	}
}
