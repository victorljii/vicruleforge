package evalset_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/evalset"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const goCases = "../../testdata/eval/go"

func TestLoad(t *testing.T) {
	cases, err := evalset.Load(goCases)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 4 {
		t.Fatalf("读到 %d 个用例", len(cases))
	}
	for _, c := range cases {
		if c.Spec == "" || len(c.Bad) == 0 || len(c.Good) == 0 || c.GoldenBody == "" ||
			len(c.HoldoutInvalid) == 0 || len(c.HoldoutValid) == 0 {
			t.Errorf("用例 %s 不完整：%+v", c.Name, c)
		}
	}
}

func TestLoadCaseErrors(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "用例A")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := evalset.Load(root)
	var cause *os.PathError
	if !errors.As(err, &cause) || !errors.Is(err, os.ErrNotExist) || err.Error() != "failed to read case 用例A: "+cause.Error() {
		t.Errorf("missing file: %v", err)
	}
	for _, name := range []string{"spec.md", "golden.yml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err = evalset.Load(root)
	if err == nil || err.Error() != "failed to read case 用例A: missing spec.md or bad*.go" {
		t.Fatalf("incomplete case: %v", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); got != "读取用例 用例A 失败：缺少 spec.md 或 bad*.go" {
		t.Fatalf("zh-CN = %q", got)
	}
}

// 标准规则必须通过所有示例和隐藏用例，证明这些用例确实能写成 ast-grep 规则。
func TestGoldenRulesPass(t *testing.T) {
	d := &stages.Deps{AstGrep: astgreptest.Runner(t), Lang: golang.New()}
	cases, err := evalset.Load(goCases)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			s := &stages.Session{
				Meta:     rule.Meta{ID: c.Name, Language: "go", Severity: "warning", Message: "m"},
				RuleBody: c.GoldenBody,
				WorkDir:  t.TempDir(),
			}
			bad := append(append([]string{}, c.Bad...), c.HoldoutInvalid...)
			good := append(append([]string{}, c.Good...), c.HoldoutValid...)
			if err := stages.Prepare(d, s, bad, good); err != nil {
				t.Fatal(err)
			}
			a, err := stages.Verify(context.Background(), d, s)
			if err != nil {
				t.Fatal(err)
			}
			if !a.Passed() {
				t.Fatalf("problems = %v, failures = %+v", a.Problems, a.Failures)
			}
		})
	}
}
