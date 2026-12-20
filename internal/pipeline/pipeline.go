// Package pipeline 按固定顺序编排各阶段，打印进度并写运行记录。
package pipeline

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
)

type Input struct {
	Spec      string
	Purpose   string `json:",omitempty"`
	Bad       []string
	Good      []string
	Overrides stages.Overrides
	MaxRepair int
}

type Result struct {
	RuleID      string
	RuleYAML    string
	TestsYAML   string
	Triage      stages.TriageResult
	Repairs     int  // 总修复次数，含规则纠错和人工引导。
	Corrections int  `json:",omitempty"`
	Guided      bool `json:",omitempty"`
	Warnings    []string
}

type RepairExhaustedError struct {
	Rounds      int
	Corrections int
	Guided      bool
	Last        stages.Attempt
}

func (e *RepairExhaustedError) Error() string { return e.Localize(i18n.Locale{}) }

func (e *RepairExhaustedError) Localize(l i18n.Locale) string {
	var detail string
	if e.Corrections > 0 {
		detail = l.T("pipeline.corrections", i18n.Data{"Count": e.Corrections, "Guided": e.Guided})
	} else if e.Guided {
		detail = l.T("pipeline.guided_detail")
	}
	return l.T("pipeline.exhausted", i18n.Data{
		"Count": e.Rounds, "Detail": detail, "Summary": summarize(l, &e.Last),
	})
}

type Pipeline struct {
	Deps     *stages.Deps
	Log      *runlog.Log
	Progress io.Writer
	// RepairHint 仅由交互向导提供；自动额度耗尽时，非空提示授权额外修复一次。
	RepairHint func() (string, error)
}

// Run 根据规范和用例生成新规则并验证结果。
func (p *Pipeline) Run(ctx context.Context, in Input) (*Result, error) {
	return p.run(ctx, in, nil)
}

// Refine 用完整规范和全部新旧用例验证原规则，仅在失败时修复规则主体。
// MaxRepair 为 0 时只做本地验证，不需要模型。结果中的 Triage 为零值。
func (p *Pipeline) Refine(ctx context.Context, in Input, originalYAML string) (*Result, error) {
	return p.run(ctx, in, &originalYAML)
}

func (p *Pipeline) run(ctx context.Context, in Input, original *string) (res *Result, err error) {
	l := i18n.From(ctx)
	defer func() {
		if err != nil {
			p.record(l, "error", map[string]string{"error": l.Error(err)})
		}
	}()
	// 用例目录放在系统临时目录：放进仓库里可能被 .gitignore 规则挡住，ast-grep 会跳过。
	work, err := os.MkdirTemp("", "vicruleforge-work-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	s := &stages.Session{Spec: in.Spec, Purpose: in.Purpose, WorkDir: work}
	p.record(l, "input", in)

	if original == nil {
		if err := stages.Prepare(p.Deps, s, in.Bad, in.Good); err != nil {
			return nil, err
		}
		err = p.generate(ctx, s, in.Overrides)
	} else {
		if err := p.loadOriginal(s, *original, in.Overrides); err != nil {
			return nil, err
		}
		err = stages.PrepareFrozen(p.Deps, s, in.Bad, in.Good)
	}
	if err != nil {
		return nil, err
	}
	return p.verifyAndRepair(ctx, s, in.MaxRepair)
}

func (p *Pipeline) loadOriginal(s *stages.Session, original string, overrides stages.Overrides) error {
	meta, body, err := rule.Split(original)
	if err != nil {
		return err
	}
	if overrides.RuleID != "" && overrides.RuleID != meta.ID {
		return i18n.NewError("pipeline.id_mismatch", i18n.Data{"Requested": overrides.RuleID, "Original": meta.ID})
	}
	if lang := p.Deps.Lang.ID(); lang != meta.Language {
		return i18n.NewError("pipeline.language_mismatch", i18n.Data{"Requested": lang, "Original": meta.Language})
	}
	if overrides.Severity == "" || overrides.Severity == meta.Severity {
		s.OriginalYAML = original
	} else {
		if !rule.ValidSeverity(overrides.Severity) {
			return i18n.NewError("stages.invalid_severity", i18n.Data{"Severity": overrides.Severity})
		}
		meta.Severity = overrides.Severity
	}
	s.Meta, s.RuleBody = meta, body
	return nil
}

func (p *Pipeline) generate(ctx context.Context, s *stages.Session, overrides stages.Overrides) error {
	l := i18n.From(ctx)
	p.say(l, "pipeline.triage")
	err := stages.Triage(ctx, p.Deps, s, overrides)
	p.record(l, "triage", s.Triage)
	if err != nil {
		return err
	}
	p.say(l, verdictMessage[s.Triage.Verdict], i18n.Data{"Reason": s.Triage.Reason})
	for _, limitation := range s.Triage.Limitations {
		p.say(l, "pipeline.limitation", i18n.Data{"Limitation": limitation})
	}
	if err := stages.Inspect(ctx, p.Deps, s); err != nil {
		return err
	}
	p.say(l, "pipeline.generate", i18n.Data{"ID": s.Meta.ID})
	return stages.Synthesize(ctx, p.Deps, s)
}

const maxCorrections = 2

func (p *Pipeline) verifyAndRepair(ctx context.Context, s *stages.Session, maxRepair int) (*Result, error) {
	l := i18n.From(ctx)
	p.record(l, "cases", s.Cases)
	if len(s.Codes(stages.ExpectInvalid)) == 0 {
		return nil, i18n.NewError("pipeline.missing_invalid")
	}
	var rounds, corrections int
	for {
		a, err := stages.Verify(ctx, p.Deps, s)
		if err != nil {
			return nil, err
		}
		p.record(l, "attempt", a)
		if a.Passed() {
			p.say(l, "pipeline.passed", i18n.Data{"Count": len(s.Cases)})
			break
		}
		p.say(l, "pipeline.failed", i18n.Data{"Summary": summarize(l, a)})
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 被拒绝的规则未跑用例；只按本次失败原因消耗对应额度。
		rejected := len(a.Problems) != 0
		exhausted := &RepairExhaustedError{
			Rounds: len(s.Attempts) - 1, Corrections: corrections, Guided: s.RepairHint != "", Last: *a,
		}
		switch {
		case maxRepair <= 0 || exhausted.Guided:
			return nil, exhausted
		case rejected && corrections < maxCorrections:
			corrections++
			p.say(l, "pipeline.correct", i18n.Data{"Round": corrections, "Limit": maxCorrections})
		case !rejected && rounds < maxRepair:
			rounds++
			p.say(l, "pipeline.repair", i18n.Data{"Round": rounds})
		case p.RepairHint == nil:
			return nil, exhausted
		default:
			hint, err := p.RepairHint()
			if err != nil {
				return nil, err
			}
			s.RepairHint = strings.TrimSpace(hint)
			if s.RepairHint == "" {
				return nil, exhausted
			}
			p.say(l, "pipeline.guided")
		}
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
	res := &Result{
		RuleID:      s.Meta.ID,
		RuleYAML:    s.LastAttempt().RuleYAML,
		TestsYAML:   tests,
		Triage:      s.Triage,
		Repairs:     len(s.Attempts) - 1,
		Corrections: corrections,
		Guided:      s.RepairHint != "",
		Warnings:    s.Warnings,
	}
	p.record(l, "result", res)
	return res, nil
}

var verdictMessage = map[string]string{
	"expressible":   "pipeline.expressible",
	"partial":       "pipeline.partial",
	"unexpressible": "pipeline.unexpressible",
}

func summarize(l i18n.Locale, a *stages.Attempt) string {
	if len(a.Problems) > 0 {
		return l.T("pipeline.rejected", i18n.Data{"Problems": a.ProblemSummary(l)})
	}
	var missing, noisy int
	for _, f := range a.Failures {
		if f.Kind == stages.Missing {
			missing++
		} else {
			noisy++
		}
	}
	return l.T("pipeline.failures", i18n.Data{"Missing": missing, "Noisy": noisy})
}

func (p *Pipeline) say(l i18n.Locale, id string, data ...i18n.Data) {
	if p.Progress != nil {
		fmt.Fprintln(p.Progress, l.T(id, data...))
	}
}

func (p *Pipeline) record(l i18n.Locale, kind string, v any) {
	if err := p.Log.Record(kind, v); err != nil {
		p.say(l, "pipeline.log_failed", i18n.Data{"Err": l.Error(err)})
	}
}
