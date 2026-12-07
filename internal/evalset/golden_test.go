package evalset_test

import (
	"context"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/evalset"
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
