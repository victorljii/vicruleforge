package pipeline_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/runlog"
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

func newPipelineWithLog(
	t *testing.T, sc *llm.Scripted, progress *bytes.Buffer,
) (*pipeline.Pipeline, *runlog.Log) {
	t.Helper()
	lg, err := runlog.Create(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p := newPipeline(t, sc, progress)
	p.Log = lg
	return p, lg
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
	zh, _ := i18n.Match("zh-CN")
	in := input(3)
	in.Purpose = "避免资源累积到函数返回才释放"
	res, err := newPipeline(t, sc, &progress).Run(i18n.With(t.Context(), zh), in)
	if err != nil {
		t.Fatalf("%v\n进度：\n%s", err, progress.String())
	}
	for _, req := range sc.Requests {
		if !strings.Contains(req.Messages[0].Content, "<purpose>\n"+in.Purpose+"\n</purpose>") {
			t.Errorf("%s 未收到设计目的", req.Stage)
		}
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
	var progress bytes.Buffer
	_, err := newPipeline(t, sc, &progress).Run(context.Background(), input(0))
	var re *pipeline.RepairExhaustedError
	if !errors.As(err, &re) || re.Rounds != 0 || len(re.Last.Failures) != 1 {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"Triage", "Generating rule no-defer-in-loop", "False positives: 1"} {
		if !strings.Contains(progress.String(), want) {
			t.Errorf("missing %q in %s", want, &progress)
		}
	}
	if !strings.Contains(err.Error(), "0 repair rounds") {
		t.Fatalf("err = %v", err)
	}
}

func TestRepairExhaustedIncludesCorrectionAndHint(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	for _, tc := range []struct {
		rounds, corrections int
		guided              bool
		english, chinese    string
	}{
		{1, 0, true, "1 repair round (including 1 guided repair)", "修复 1 轮（含人工提示 1 轮）"},
		{2, 2, false, "2 repair rounds (including 2 rule corrections)", "修复 2 轮（含规则纠错 2 轮）"},
		{3, 1, true, "3 repair rounds (including 1 rule correction and 1 guided repair)", "修复 3 轮（含规则纠错 1 轮、人工提示 1 轮）"},
	} {
		e := &pipeline.RepairExhaustedError{
			Rounds: tc.rounds, Corrections: tc.corrections, Guided: tc.guided,
			Last: stages.Attempt{Problems: []string{"external error"}},
		}
		if !strings.Contains(e.Error(), tc.english) || !strings.Contains(zh.Error(e), tc.chinese) ||
			!strings.Contains(e.Error(), "external error") || !strings.Contains(zh.Error(e), "external error") {
			t.Errorf("en = %q, zh = %q", e.Error(), zh.Error(e))
		}
	}
}

func TestRepairExhaustedRelocalizesRuleProblems(t *testing.T) {
	const invalid = `{"rule_body_yaml":"fix: x\n","rationale":"r","extra_cases":[]}`
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", invalid)
	zh, _ := i18n.Match("zh-CN")
	var progress bytes.Buffer
	_, err := newPipeline(t, sc, &progress).Run(i18n.With(t.Context(), zh), input(0))
	var e *pipeline.RepairExhaustedError
	if !errors.As(err, &e) || len(e.Last.Problems) != 2 || !strings.Contains(progress.String(), "缺少 rule") {
		t.Fatalf("err = %v, progress = %s", err, &progress)
	}
	if !strings.Contains(zh.Error(e), "缺少 rule") || !strings.Contains(e.Error(), "missing rule") {
		t.Fatalf("en = %q, zh = %q", e.Error(), zh.Error(e))
	}
}

func TestRunRequiresViolatingCase(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad)
	in := pipeline.Input{
		Spec: "for 循环体里禁止直接 defer", Good: []string{goodExample}, MaxRepair: 3,
	}
	zh, _ := i18n.Match("zh-CN")
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Run(i18n.With(t.Context(), zh), in)
	if err == nil || !strings.Contains(zh.Error(err), "没有可用的违规用例") {
		t.Fatalf("err = %v", err)
	}
	for _, req := range sc.Requests {
		if req.Stage == "repair" {
			t.Fatal("不应请求 repair")
		}
	}
}

func TestRunLogSuccessArtifacts(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad).Add("repair", fixed)
	var progress bytes.Buffer
	p, lg := newPipelineWithLog(t, sc, &progress)
	_, err := p.Run(context.Background(), input(3))
	if err != nil {
		t.Fatalf("%v\n进度：\n%s", err, progress.String())
	}
	dir := lg.Dir()
	assertGlobCount(t, dir, "*-cases.json", 1)
	assertGlobCount(t, dir, "*-result.json", 1)
	assertGlobCount(t, dir, "*-error.json", 0)
}

func TestRunLogFailureOnRepairExhausted(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad)
	p, lg := newPipelineWithLog(t, sc, &bytes.Buffer{})
	zh, _ := i18n.Match("zh-CN")
	_, err := p.Run(i18n.With(t.Context(), zh), input(0))
	if err == nil {
		t.Fatal("expected error")
	}
	dir := lg.Dir()
	assertGlobCount(t, dir, "*-result.json", 0)
	errFiles := assertGlobCount(t, dir, "*-error.json", 1)
	var payload struct {
		Error string `json:"error"`
	}
	data, err := os.ReadFile(errFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Error, "修复 0 轮") {
		t.Fatalf("error json = %q", payload.Error)
	}
}

func assertGlobCount(t *testing.T, dir, pattern string, want int) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != want {
		t.Fatalf("glob %q: got %d files %v, want %d", pattern, len(matches), matches, want)
	}
	return matches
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
