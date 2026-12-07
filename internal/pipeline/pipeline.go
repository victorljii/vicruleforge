// Package pipeline 按固定顺序编排各阶段，打印进度并写运行记录。
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
)

type Input struct {
	Spec      string
	Bad       []string
	Good      []string
	Overrides stages.Overrides
	MaxRepair int
}

type Result struct {
	RuleID    string
	RuleYAML  string
	TestsYAML string
	Triage    stages.TriageResult
	Repairs   int
	Warnings  []string
}

type RepairExhaustedError struct {
	Rounds int
	Last   stages.Attempt
}

func (e *RepairExhaustedError) Error() string {
	return fmt.Sprintf("修复 %d 轮后规则仍未通过测试：%s", e.Rounds, summarize(&e.Last))
}

type Pipeline struct {
	Deps     *stages.Deps
	Log      *runlog.Log
	Progress io.Writer
}

func (p *Pipeline) Run(ctx context.Context, in Input) (res *Result, err error) {
	defer func() {
		if err != nil {
			p.record("error", map[string]string{"error": err.Error()})
		}
	}()
	// 用例目录放在系统临时目录：放进仓库里可能被 .gitignore 规则挡住，ast-grep 会跳过。
	work, err := os.MkdirTemp("", "vicruleforge-work-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	s := &stages.Session{Spec: in.Spec, WorkDir: work}
	p.record("input", in)

	if err := stages.Prepare(p.Deps, s, in.Bad, in.Good); err != nil {
		return nil, err
	}
	p.say("分诊中…")
	err = stages.Triage(ctx, p.Deps, s, in.Overrides)
	p.record("triage", s.Triage)
	if err != nil {
		return nil, err
	}
	p.say("分诊结论：%s。%s", verdictLabel[s.Triage.Verdict], s.Triage.Reason)
	for _, l := range s.Triage.Limitations {
		p.say("  局限：%s", l)
	}
	if err := stages.Inspect(ctx, p.Deps, s); err != nil {
		return nil, err
	}
	p.say("生成规则 %s…", s.Meta.ID)
	if err := stages.Synthesize(ctx, p.Deps, s); err != nil {
		return nil, err
	}
	p.record("cases", s.Cases)
	if len(s.Codes(stages.ExpectInvalid)) == 0 {
		return nil, errors.New("没有可用的违规用例：请用 --bad 提供至少一个违规示例")
	}
	for round := 0; ; round++ {
		a, err := stages.Verify(ctx, p.Deps, s)
		if err != nil {
			return nil, err
		}
		p.record("attempt", a)
		if a.Passed() {
			p.say("校验通过：%d 条用例全部符合预期", len(s.Cases))
			break
		}
		p.say("校验未通过：%s", summarize(a))
		if round >= in.MaxRepair {
			return nil, &RepairExhaustedError{Rounds: round, Last: *a}
		}
		p.say("第 %d 轮修复…", round+1)
		if err := stages.Repair(ctx, p.Deps, s); err != nil {
			return nil, err
		}
	}

	tests, err := rule.MarshalTests(rule.TestFile{
		ID:      s.Meta.ID,
		Valid:   s.Codes(stages.ExpectValid),
		Invalid: s.Codes(stages.ExpectInvalid),
	})
	if err != nil {
		return nil, err
	}
	res = &Result{
		RuleID:    s.Meta.ID,
		RuleYAML:  s.LastAttempt().RuleYAML,
		TestsYAML: tests,
		Triage:    s.Triage,
		Repairs:   len(s.Attempts) - 1,
		Warnings:  s.Warnings,
	}
	p.record("result", res)
	return res, nil
}

var verdictLabel = map[string]string{
	"expressible":   "能表达",
	"partial":       "部分能表达",
	"unexpressible": "不能表达",
}

func summarize(a *stages.Attempt) string {
	if len(a.Problems) > 0 {
		return "规则被拒绝：" + strings.Join(a.Problems, "；")
	}
	var missing, noisy int
	for _, f := range a.Failures {
		if f.Kind == stages.Missing {
			missing++
		} else {
			noisy++
		}
	}
	return fmt.Sprintf("漏报 %d 条，误报 %d 条", missing, noisy)
}

func (p *Pipeline) say(format string, args ...any) {
	if p.Progress != nil {
		fmt.Fprintf(p.Progress, format+"\n", args...)
	}
}

func (p *Pipeline) record(kind string, v any) {
	if err := p.Log.Record(kind, v); err != nil {
		p.say("写运行记录失败：%v", err)
	}
}
