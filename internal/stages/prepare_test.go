package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func TestPrepareNormalizesAndNamesCases(t *testing.T) {
	d := &stages.Deps{Lang: golang.New()}
	s := &stages.Session{}
	if err := stages.Prepare(d, s, []string{"defer x()", "go f()"}, []string{"x()"}); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range s.Cases {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "user-invalid-1,user-invalid-2,user-valid-1" {
		t.Fatalf("names = %s", got)
	}
	if !strings.HasPrefix(s.Cases[0].Code, "package p\n") {
		t.Fatalf("没有补全：%q", s.Cases[0].Code)
	}
}

func TestPrepareRejectsBrokenExample(t *testing.T) {
	d := &stages.Deps{Lang: golang.New()}
	err := stages.Prepare(d, &stages.Session{}, nil, []string{"func f( {"})
	zh, _ := i18n.Match("zh-CN")
	if err == nil || !strings.Contains(zh.Error(err), "第 1 个合规示例") || !strings.Contains(err.Error(), "compliant example 1") {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectDumpsOnlyUserCases(t *testing.T) {
	ag := &fakeAstGrep{tree: "source_file\n"}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	s := &stages.Session{}
	s.AddCase(stages.OriginUser, stages.ExpectInvalid, "package p\n")
	s.AddCase(stages.OriginModel, stages.ExpectValid, "package q\n")
	if err := stages.Inspect(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if s.Cases[0].AST != "source_file\n" || s.Cases[1].AST != "" || len(ag.dumped) != 1 {
		t.Fatalf("cases = %+v, dumped = %v", s.Cases, ag.dumped)
	}
}
