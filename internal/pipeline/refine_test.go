package pipeline_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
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

func TestRefinePurposePreservesRuleSource(t *testing.T) {
	const source = "# 保留原有注释\n" + originalRule
	in := pipeline.Input{
		Spec: "禁止在循环中 defer", Purpose: "避免资源累积", Bad: []string{oldBad},
		Overrides: stages.Overrides{Severity: "warning"},
	}
	p := newPipeline(t, llm.NewScripted(), &bytes.Buffer{})
	res, err := p.Refine(t.Context(), in, source)
	if err != nil || res.RuleYAML != source {
		t.Fatalf("只改目的不应重写规则：%+v，%v", res, err)
	}
	in.Overrides.Severity = "error"
	res, err = p.Refine(t.Context(), in, source)
	if err != nil || !strings.Contains(res.RuleYAML, "severity: error") {
		t.Fatalf("显式修改严重级别时必须更新规则：%+v，%v", res, err)
	}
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

const duplicateHas = `{"rule_body_yaml":"rule:\n  kind: for_statement\n  has: {kind: block}\n  has: {kind: block}\n","rationale":"bad yaml"}`

func TestRepairCorrectsRejectedRuleAfterLastRound(t *testing.T) {
	sc := llm.NewScripted().Add("repair", duplicateHas, fixed)
	var progress bytes.Buffer
	p, log := newPipelineWithLog(t, sc, &progress)
	zh, _ := i18n.Match("zh-CN")
	res, err := p.Refine(i18n.With(t.Context(), zh), input(1), originalRule)
	if err != nil {
		t.Fatalf("%v\n%s", err, &progress)
	}
	if len(sc.Requests) != 2 || res.Repairs != 2 || !strings.Contains(progress.String(), "规则纠错") {
		t.Fatalf("应单独纠错一次：%s", &progress)
	}
	prompt := sc.Requests[1].Messages[0].Content
	for _, want := range []string{"has", "user-valid-1", "func()", "Syntax tree:"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("纠错时丢失 %q：%s", want, prompt)
		}
	}
	assertGlobCount(t, log.Dir(), "*-attempt.json", 3)
	assertGlobCount(t, log.Dir(), "*-cases.json", 1)
}

func TestRepairCorrectionLimitIsPerRun(t *testing.T) {
	const stillNoisy = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":"r"}`
	sc := llm.NewScripted().Add("repair", duplicateHas, stillNoisy, duplicateHas, duplicateHas)
	var progress bytes.Buffer
	zh, _ := i18n.Match("zh-CN")
	_, err := newPipeline(t, sc, &progress).Refine(i18n.With(t.Context(), zh), input(3), originalRule)
	var exhausted *pipeline.RepairExhaustedError
	if !errors.As(err, &exhausted) || len(exhausted.Last.Problems) == 0 || len(sc.Requests) != 4 {
		t.Fatalf("应在两次纠错后停止：%v，调用 %d 次\n%s", err, len(sc.Requests), &progress)
	}
	if !strings.Contains(zh.Error(err), "纠错 2") {
		t.Fatalf("错误信息缺少纠错轮数：%v", err)
	}
}

func TestRepairHintContinuesSameSessionOnce(t *testing.T) {
	const wrong = `{"rule_body_yaml":"rule:\n  kind: go_statement\n","rationale":"try a different kind"}`
	const hint = "检查匿名函数的边界"
	for _, tc := range []struct {
		name, hint, reply string
		limit, calls      int
		pass              bool
	}{
		{"继续", hint, fixed, 1, 2, true},
		{"不会反复询问", hint, wrong, 1, 2, false},
		{"不重置纠错预算", hint, duplicateHas, 1, 2, false},
		{"留空结束", "  ", fixed, 1, 1, false},
		{"本地验证不询问", hint, fixed, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc := llm.NewScripted().Add("repair", wrong, tc.reply)
			p, log := newPipelineWithLog(t, sc, &bytes.Buffer{})
			asks := 0
			p.RepairHint = func() (string, error) {
				asks++
				return tc.hint, nil
			}
			_, err := p.Refine(t.Context(), input(tc.limit), originalRule)
			var exhausted *pipeline.RepairExhaustedError
			if tc.pass != (err == nil) || (err != nil && !errors.As(err, &exhausted)) {
				t.Fatalf("unexpected error: %v", err)
			}
			if asks != tc.limit || len(sc.Requests) != tc.calls {
				t.Fatalf("asks=%d, requests=%d", asks, len(sc.Requests))
			}
			if tc.calls == 2 {
				prompt := sc.Requests[1].Messages[0].Content
				for _, want := range []string{hint, "go_statement", "user-invalid-1", "user-valid-1"} {
					if !strings.Contains(prompt, want) {
						t.Errorf("继续修复缺少 %q", want)
					}
				}
			}
			assertGlobCount(t, log.Dir(), "*-cases.json", 1)
			assertGlobCount(t, log.Dir(), "*-attempt.json", tc.calls+1)
		})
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
			zh, _ := i18n.Match("zh-CN")
			_, err := newPipeline(t, sc, &bytes.Buffer{}).Refine(i18n.With(t.Context(), zh), in, tt.original)
			if err == nil || !strings.Contains(zh.Error(err), tt.want) || len(sc.Requests) != 0 {
				t.Fatalf("err = %v, want %q, requests = %d", err, tt.want, len(sc.Requests))
			}
		})
	}
}
