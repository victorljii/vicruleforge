package pipeline_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const (
	originalRule = `id: no-defer-in-loop
language: go
severity: warning
message: 不要在循环中 defer
rule:
  matches: loop-defer
constraints: {}
utils:
  loop-defer:
    kind: defer_statement
    inside:
      kind: for_statement
      stopBy: end
`
	oldBad  = "package old\n\nfunc f() { for { defer closeFile() } }\n"
	oldGood = "package old\n\nfunc g() { defer closeFile() }\n"
)

func TestRefinePassesWithoutModel(t *testing.T) {
	sc := llm.NewScripted()
	p, log := newPipelineWithLog(t, sc, &bytes.Buffer{})
	in := pipeline.Input{
		Spec: "禁止在循环中 defer", Bad: []string{oldBad}, Good: []string{oldGood}, MaxRepair: 3,
	}
	res, err := p.Refine(t.Context(), in, originalRule)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Requests) != 0 || res.Repairs != 0 || res.RuleID != "no-defer-in-loop" || res.RuleYAML != originalRule {
		t.Fatalf("requests = %d, res = %+v", len(sc.Requests), res)
	}
	assertGlobCount(t, log.Dir(), "*-attempt.json", 1)
	assertGlobCount(t, log.Dir(), "*-result.json", 1)
	assertGlobCount(t, log.Dir(), "*-triage.json", 0)
}

func TestRefineKeepsCompleteSourcesVerbatim(t *testing.T) {
	p := newPipeline(t, llm.NewScripted(), &bytes.Buffer{})
	p.Deps.LLM = nil
	in := pipeline.Input{
		Bad:  []string{strings.ReplaceAll(oldBad, "\n", "\r\n")},
		Good: []string{strings.TrimSuffix(oldGood, "\n")},
	}
	res, err := p.Refine(t.Context(), in, originalRule)
	if err != nil {
		t.Fatal(err)
	}
	var got rule.TestFile
	if err := yaml.Unmarshal([]byte(res.TestsYAML), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Invalid, in.Bad) || !reflect.DeepEqual(got.Valid, in.Good) {
		t.Fatalf("完整源码发生变化：invalid=%q valid=%q", got.Invalid, got.Valid)
	}
}

func TestRefineSeparatesPromptFenceFromFrozenSource(t *testing.T) {
	sc := llm.NewScripted().Add("repair", fixed)
	const good = "package old\nfunc f() { for { func() { defer closeFile() }() } }"
	in := pipeline.Input{Bad: []string{oldBad}, Good: []string{good}, MaxRepair: 1}
	res, err := newPipeline(t, sc, &bytes.Buffer{}).Refine(t.Context(), in, originalRule)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Requests) != 1 || !strings.Contains(sc.Requests[0].Messages[0].Content, good+"\n```") {
		t.Fatal("修复请求中的代码块应独占结束行")
	}
	var got rule.TestFile
	if err := yaml.Unmarshal([]byte(res.TestsYAML), &got); err != nil || !reflect.DeepEqual(got.Valid, in.Good) {
		t.Fatalf("用例被改写：%q, err = %v", got.Valid, err)
	}
}

func TestRefineRepairsOriginalWithFrozenCases(t *testing.T) {
	sc := llm.NewScripted().Add("repair", fixed)
	p, log := newPipelineWithLog(t, sc, &bytes.Buffer{})
	in := pipeline.Input{
		Spec: "禁止在循环中 defer\n追加：匿名函数除外",
		Bad:  []string{oldBad, badExample}, Good: []string{oldGood, goodExample},
		Overrides: stages.Overrides{RuleID: "no-defer-in-loop", Severity: "error"}, MaxRepair: 1,
	}
	res, err := p.Refine(t.Context(), in, originalRule)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Requests) != 1 || sc.Requests[0].Stage != "repair" || res.Repairs != 1 {
		t.Fatalf("requests = %d, repairs = %d", len(sc.Requests), res.Repairs)
	}
	prompt := sc.Requests[0].Messages[0].Content
	for _, want := range []string{in.Spec, "matches: loop-defer", "constraints: {}", "utils:", "user-valid-2"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("修复请求缺少 %q：%s", want, prompt)
		}
	}
	for _, want := range []string{"id: no-defer-in-loop", "language: go", "severity: error", "message: 不要在循环中 defer", "func_literal"} {
		if !strings.Contains(res.RuleYAML, want) {
			t.Errorf("修复结果缺少 %q：%s", want, res.RuleYAML)
		}
	}
	var got rule.TestFile
	if err := yaml.Unmarshal([]byte(res.TestsYAML), &got); err != nil {
		t.Fatal(err)
	}
	want := rule.TestFile{
		ID:      "no-defer-in-loop",
		Invalid: []string{oldBad, "package p\n\nfunc _() {\n" + badExample + "\n}\n"},
		Valid:   []string{oldGood, "package p\n\nfunc _() {\n" + goodExample + "\n}\n"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("用例被改写：%+v", got)
	}
	assertGlobCount(t, log.Dir(), "*-cases.json", 1)
	assertGlobCount(t, log.Dir(), "*-attempt.json", 2)
}

func TestRefineLocalFailureReportsMissingAndNoisy(t *testing.T) {
	sc := llm.NewScripted()
	p, log := newPipelineWithLog(t, sc, &bytes.Buffer{})
	in := pipeline.Input{Bad: []string{oldGood}, Good: []string{oldBad}}
	_, err := p.Refine(t.Context(), in, originalRule)
	var exhausted *pipeline.RepairExhaustedError
	if !errors.As(err, &exhausted) || exhausted.Rounds != 0 || len(sc.Requests) != 0 {
		t.Fatalf("err = %v, requests = %d", err, len(sc.Requests))
	}
	want := []stages.Failure{
		{Case: "user-invalid-1", Kind: stages.Missing},
		{Case: "user-valid-1", Kind: stages.Noisy, Hits: 1},
	}
	if !reflect.DeepEqual(exhausted.Last.Failures, want) || exhausted.Last.RuleYAML != originalRule {
		t.Fatalf("last = %+v", exhausted.Last)
	}
	assertGlobCount(t, log.Dir(), "*-error.json", 1)
	assertGlobCount(t, log.Dir(), "*-result.json", 0)
}

func TestRefineRejectsRegressionOnOldCase(t *testing.T) {
	sc := llm.NewScripted().Add("repair", `{"rule_body_yaml":"rule:\n  kind: go_statement\n","rationale":"r"}`)
	in := pipeline.Input{Bad: []string{oldBad}, Good: []string{oldGood, goodExample}, MaxRepair: 1}
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Refine(t.Context(), in, originalRule)
	var exhausted *pipeline.RepairExhaustedError
	if !errors.As(err, &exhausted) || exhausted.Rounds != 1 || len(sc.Requests) != 1 {
		t.Fatalf("err = %v, requests = %d", err, len(sc.Requests))
	}
	want := []stages.Failure{{Case: "user-invalid-1", Kind: stages.Missing}}
	if !reflect.DeepEqual(exhausted.Last.Failures, want) {
		t.Fatalf("failures = %+v", exhausted.Last.Failures)
	}
}

func TestRefineRejectsIncompatibleOriginalBeforeRepair(t *testing.T) {
	for _, tt := range []struct {
		name, original string
		overrides      stages.Overrides
		want           string
	}{
		{"ID 冲突", originalRule, stages.Overrides{RuleID: "other"}, "other"},
		{"级别非法", originalRule, stages.Overrides{Severity: "fatal"}, "severity"},
		{"语言冲突", strings.Replace(originalRule, "go\n", "java\n", 1), stages.Overrides{}, "java"},
		{"禁止字段", originalRule + "fix: x\n", stages.Overrides{}, "fix"},
		{"额外字段", originalRule + "files: [a.go]\n", stages.Overrides{}, "files"},
		{"重复字段", originalRule + "id: other\n", stages.Overrides{}, "id"},
		{"多篇文档", originalRule + "---\n" + originalRule, stages.Overrides{}, "文档"},
		{"非标量", strings.Replace(originalRule, "warning", "[warning]", 1), stages.Overrides{Severity: "error"}, "severity"},
		{"空规则", "", stages.Overrides{}, "规则"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sc := llm.NewScripted()
			in := input(1)
			in.Overrides = tt.overrides
			_, err := newPipeline(t, sc, &bytes.Buffer{}).Refine(t.Context(), in, tt.original)
			if err == nil || !strings.Contains(err.Error(), tt.want) || len(sc.Requests) != 0 {
				t.Fatalf("err = %v, want %q, requests = %d", err, tt.want, len(sc.Requests))
			}
		})
	}
}
