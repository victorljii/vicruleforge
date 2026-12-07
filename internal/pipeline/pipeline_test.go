package pipeline_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const (
	triageOut = `{"verdict":"expressible","reason":"defer 和 for 都是语法结构","limitations":[],` +
		`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在 for 循环里直接 defer"}`
	tooBroad = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n    kind: for_statement\n` +
		`    stopBy: end\n","rationale":"r","extra_cases":[]}`
	fixed = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n    kind: for_statement\n` +
		`    stopBy:\n      kind: func_literal\n","rationale":"在匿名函数处停下"}`
	badExample  = "for _, p := range paths {\n\tf, _ := os.Open(p)\n\tdefer f.Close()\n}"
	goodExample = "for _, p := range paths {\n\tfunc() {\n\t\tf, _ := os.Open(p)\n\t\tdefer f.Close()\n\t}()\n}"
)

func newPipeline(t *testing.T, sc *llm.Scripted, progress *bytes.Buffer) *pipeline.Pipeline {
	t.Helper()
	d := &stages.Deps{LLM: sc, AstGrep: astgreptest.Runner(t), Lang: golang.New()}
	return &pipeline.Pipeline{Deps: d, Progress: progress}
}

func input(maxRepair int) pipeline.Input {
	return pipeline.Input{
		Spec: "for 循环体里禁止直接 defer", Bad: []string{badExample}, Good: []string{goodExample},
		MaxRepair: maxRepair,
	}
}

func TestRunRepairsUntilPass(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad).Add("repair", fixed)
	var progress bytes.Buffer
	res, err := newPipeline(t, sc, &progress).Run(context.Background(), input(3))
	if err != nil {
		t.Fatalf("%v\n进度：\n%s", err, progress.String())
	}
	if res.RuleID != "no-defer-in-loop" || res.Repairs != 1 {
		t.Fatalf("res = %+v", res)
	}
	if !strings.Contains(res.RuleYAML, "func_literal") || !strings.Contains(res.TestsYAML, "invalid:") {
		t.Fatalf("rule:\n%s\ntests:\n%s", res.RuleYAML, res.TestsYAML)
	}
	for _, want := range []string{"能表达", "误报 1 条", "第 1 轮修复", "校验通过"} {
		if !strings.Contains(progress.String(), want) {
			t.Errorf("进度缺少 %q：\n%s", want, progress.String())
		}
	}
}

func TestRunStopsWhenRepairsExhausted(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad)
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Run(context.Background(), input(0))
	var re *pipeline.RepairExhaustedError
	if !errors.As(err, &re) || re.Rounds != 0 || len(re.Last.Failures) != 1 {
		t.Fatalf("err = %v", err)
	}
}

func TestRunStopsWhenUnexpressible(t *testing.T) {
	out := `{"verdict":"unexpressible","reason":"需要类型信息","limitations":[],` +
		`"rule_id":"x","severity":"warning","message":"m"}`
	sc := llm.NewScripted().Add("triage", out)
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Run(context.Background(), input(3))
	var ue *stages.UnexpressibleError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v", err)
	}
}
