// Package wizard 引导用户一步步完成一条规则：规范、设计目的、违规用例、合规用例、生成、保存。
// 它只通过 ask.Prompter 和用户交互，每完成一步就把草稿落盘。
package wizard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

// ErrAborted 表示用户中途退出，草稿已经保存。
var ErrAborted = i18n.NewError("wizard.aborted")

// Seed 是命令行上已经给出的信息，只用于新建的草稿。
type Seed struct {
	// Language 为空时，继续已有草稿沿用原语言，新建使用默认语言。
	Language   string
	Spec       string
	Purpose    string
	PurposeSet bool // 即使显式传入空字符串也视为已确认。
	Severity   string
	Bad        []draft.Case
	Good       []draft.Case
}

func (s Seed) empty() bool {
	return s.Spec == "" && !s.PurposeSet && len(s.Bad) == 0 && len(s.Good) == 0
}

// Generator 跑一次流水线，返回通过测试的规则和测试文件。
type Generator func(ctx context.Context, l lang.Language, d draft.Draft) (*draft.Result, error)

// Wizard 按步骤收集规范与用例，生成规则并写入用户选择的目录。
type Wizard struct {
	// Locale 也供 Run/Refine 副本之外的 AskRepairHint 使用。
	Locale    i18n.Locale
	Ask       ask.Prompter
	Store     draft.Store
	Languages *lang.Registry
	Generate  Generator
	// Suggest 为空时不提供 AI 生成用例。
	Suggest Suggester
	Out     io.Writer
	// Cwd 是引用文件和保存目录的相对路径起点。
	Cwd        string
	BundlesDir string
	ExtraDir   string
	language   lang.Language
}

type state int

const (
	stateReview state = iota
	stateGenerate
	stateResult
	stateSave
)

// 使用调用方指定的语言；未指定时继承上下文。生成和建议回调沿用同一语言。
func (w *Wizard) withLocale(ctx context.Context) context.Context {
	if w.Locale == (i18n.Locale{}) {
		w.Locale = i18n.From(ctx)
		return ctx
	}
	return i18n.With(ctx, w.Locale)
}

// Run 打开或新建名为 id 的草稿，补齐缺失步骤后生成并保存。
func (w Wizard) Run(ctx context.Context, id string, seed Seed) error {
	ctx = w.withLocale(ctx)
	d, err := w.open(id, seed)
	if err == nil {
		w.language, err = w.Languages.Get(d.Language)
	}
	if err == nil {
		err = w.fill(ctx, d)
	}
	return w.finish(err, d)
}

func (w *Wizard) finish(err error, d *draft.Draft) error {
	if errors.Is(err, ask.ErrCanceled) {
		err = ErrAborted
	}
	if err != nil && d != nil && w.Store.Exists(d.ID) {
		w.printf("\n")
		if d.Revision != nil && d.Revision.Dir != "" {
			w.line("wizard.resume_refine", i18n.Data{"ID": d.ID})
		} else {
			w.line("wizard.resume_new", i18n.Data{"ID": d.ID})
		}
	}
	return err
}

func (w *Wizard) open(id string, seed Seed) (*draft.Draft, error) {
	d, err := w.Store.Load(id)
	var corrupt *draft.CorruptError
	switch {
	case errors.Is(err, draft.ErrNotFound):
		return w.create(id, seed)
	case errors.As(err, &corrupt):
		bak, qerr := w.Store.Quarantine(id)
		if qerr != nil {
			return nil, qerr
		}
		w.line("wizard.draft.corrupt", i18n.Data{"Backup": bak})
		return w.create(id, seed)
	case err != nil:
		return nil, err
	}
	if d.Revision.External() {
		return nil, i18n.NewError("wizard.draft.external", i18n.Data{"ID": id})
	}
	if d.Revision != nil && d.Revision.Primary {
		return nil, i18n.NewError("wizard.draft.refine_exists", i18n.Data{"ID": id})
	}
	if d.Language == "" {
		d.Language = lang.DefaultID
	}
	w.line("wizard.draft.existing", i18n.Data{"ID": id, "Time": d.UpdatedAt.Format("2006-01-02 15:04")})
	w.printSummary(d)
	choices := w.draftChoices(d.Language, seed.Language)
	for {
		key, err := w.Ask.Choose(w.Locale.T("wizard.draft.choose"), choices)
		if err != nil {
			return nil, err
		}
		switch key {
		case "cancel":
			return d, ErrAborted
		case "continue":
			if !seed.empty() {
				w.line("wizard.draft.ignored")
			}
			return d, nil
		case "rename":
			return w.createWithNewName(seed)
		case "overwrite":
			fresh, err := seed.draft(id)
			if err != nil {
				return nil, err
			}
			confirmed, err := w.confirmOverwrite(fresh)
			if err != nil {
				return nil, err
			}
			if confirmed {
				return w.overwrite(fresh)
			}
		}
	}
}

func (w *Wizard) draftChoices(language, requested string) []ask.Choice {
	first := w.choice("continue", "wizard.draft.continue")
	if requested != "" && requested != language {
		w.line("wizard.draft.conflict", i18n.Data{"Language": language, "Requested": requested})
		first = w.choice("cancel", "wizard.draft.cancel")
	}
	return []ask.Choice{
		first,
		w.choice("rename", "wizard.draft.rename"),
		w.choice("overwrite", "wizard.draft.overwrite"),
	}
}

func (w *Wizard) confirmOverwrite(d *draft.Draft) (bool, error) {
	if d.Spec == "" {
		w.line("wizard.draft.on_submit")
	} else {
		w.line("wizard.draft.immediate")
	}
	w.line("wizard.draft.clear")
	title := w.Locale.T("wizard.draft.confirm", i18n.Data{"ID": d.ID, "Language": d.Language})
	key, err := w.Ask.Choose(title, []ask.Choice{
		w.choice("cancel", "wizard.draft.back"),
		w.choice("overwrite", "wizard.confirm_overwrite"),
	})
	return key == "overwrite", err
}

func (w *Wizard) overwrite(d *draft.Draft) (*draft.Draft, error) {
	if _, err := w.Languages.Get(d.Language); err != nil {
		return nil, err
	}
	// askSpec 只在收到有效规范后才保存。此前取消不能让空稿覆盖原稿。
	var err error
	if d.Spec == "" {
		err = w.askSpec(d)
	} else {
		err = w.Store.Save(d)
	}
	if err != nil {
		w.line("wizard.draft.preserved", i18n.Data{"ID": d.ID})
		return nil, err
	}
	return d, nil
}

func (w *Wizard) createWithNewName(seed Seed) (*draft.Draft, error) {
	newID, err := w.Ask.Text(ask.Text{
		Title: w.Locale.T("wizard.name.title"),
		Hint:  w.Locale.T("wizard.name.hint"),
		Validate: func(v string) error {
			v = strings.TrimSpace(v)
			if !rule.ValidID(v) {
				return i18n.NewError("wizard.name.invalid", i18n.Data{"Name": strconv.Quote(v)})
			}
			if w.Store.Exists(v) {
				return i18n.NewError("wizard.name.taken", i18n.Data{"Name": v})
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return w.create(strings.TrimSpace(newID), seed)
}

func (s Seed) draft(id string) (*draft.Draft, error) {
	if err := bundle.ValidateSpecText(s.Spec); err != nil {
		return nil, err
	}
	if err := bundle.ValidateSpecText(s.Purpose); err != nil {
		return nil, err
	}
	if s.Language == "" {
		s.Language = lang.DefaultID
	}
	d := &draft.Draft{
		ID: id, Language: s.Language, Spec: strings.TrimSpace(s.Spec), Severity: s.Severity,
		Purpose: strings.TrimSpace(s.Purpose), PurposeConfirmed: s.PurposeSet,
	}
	d.Cases = append(append(d.Cases, s.Bad...), s.Good...)
	return d, nil
}

func (w *Wizard) create(id string, seed Seed) (*draft.Draft, error) {
	d, err := seed.draft(id)
	if err != nil {
		return nil, err
	}
	if err := w.Store.Save(d); err != nil {
		return nil, err
	}
	return d, nil
}

// fill 补齐草稿里缺的步骤，然后进入复核和生成的循环。
func (w *Wizard) fill(ctx context.Context, d *draft.Draft) error {
	for _, text := range append([]string{d.Spec, d.Purpose}, d.Additional...) {
		if err := bundle.ValidateSpecText(text); err != nil {
			return err
		}
	}
	if strings.TrimSpace(d.Spec) == "" {
		if err := w.askSpec(d); err != nil {
			return err
		}
	}
	if !d.PurposeConfirmed {
		if err := w.askPurpose(d); err != nil {
			return err
		}
	}
	if d.Count(draft.ExpectInvalid) == 0 {
		if err := w.addCases(ctx, d, draft.ExpectInvalid); err != nil {
			return err
		}
	}
	if !d.CasesConfirmed {
		if d.Count(draft.ExpectValid) == 0 {
			w.line("wizard.case.optional")
		}
		if err := w.addCases(ctx, d, draft.ExpectValid); err != nil {
			return err
		}
		d.CasesConfirmed = true
		if err := w.Store.Save(d); err != nil {
			return err
		}
	}
	next := stateReview
	if d.Result != nil {
		w.showResult(d)
		next = stateResult
	}
	for {
		var err error
		switch next {
		case stateReview:
			next, err = w.review(ctx, d)
		case stateGenerate:
			next, err = w.generate(ctx, d)
		case stateResult:
			next, err = w.resultMenu(d)
		case stateSave:
			return w.save(d)
		}
		if err != nil {
			return err
		}
	}
}

func (w *Wizard) askSpec(d *draft.Draft) error {
	v, err := w.Ask.Text(ask.Text{
		Title:     w.Locale.T("wizard.spec.title"),
		Hint:      w.Locale.T("wizard.spec.hint", i18n.Data{"Language": d.Language}),
		Default:   d.Spec,
		Multiline: true,
		Validate: func(v string) error {
			if strings.TrimSpace(v) == "" {
				return i18n.NewError("wizard.spec.empty")
			}
			return bundle.ValidateSpecText(v)
		},
	})
	if err != nil {
		return err
	}
	d.Spec = strings.TrimSpace(v)
	return w.changed(d)
}

func (w *Wizard) askPurpose(d *draft.Draft) error {
	v, err := w.Ask.Text(ask.Text{
		Title:     w.Locale.T("wizard.purpose.title"),
		Hint:      w.Locale.T("wizard.purpose.hint"),
		Default:   d.Purpose,
		Multiline: true,
		Validate:  bundle.ValidateSpecText,
	})
	if err != nil {
		return err
	}
	previous := strings.TrimSpace(d.Purpose)
	d.Purpose = strings.TrimSpace(v)
	d.PurposeConfirmed = true
	if d.Purpose == previous {
		return w.Store.Save(d)
	}
	return w.changed(d)
}

// changed 在规范、设计目的或用例变化后清掉缓存的结果并落盘。
func (w *Wizard) changed(d *draft.Draft) error {
	d.Result = nil
	return w.Store.Save(d)
}

func (w *Wizard) review(ctx context.Context, d *draft.Draft) (state, error) {
	w.printf("\n")
	w.printSummary(d)
	choices := []ask.Choice{
		w.choice("generate", "wizard.review.generate"),
		w.choice("spec", "wizard.review.spec"),
		w.choice("purpose", "wizard.review.purpose"),
		w.choice("bad", "wizard.review.bad"),
		w.choice("good", "wizard.review.good"),
	}
	locked := 0
	if d.Revision != nil {
		locked = d.Revision.LockedCases
		choices = []ask.Choice{
			w.choice("bad", "wizard.review.missed"),
			w.choice("good", "wizard.review.false_positive"),
			w.choice("spec", "wizard.review.append"),
			w.choice("purpose", "wizard.review.purpose"),
			w.choice("generate", "wizard.review.improve"),
		}
	}
	if w.Suggest != nil {
		choices = append(choices,
			w.choice("ai_bad", "wizard.review.ai_bad"),
			w.choice("ai_good", "wizard.review.ai_good"),
		)
	}
	if len(d.Cases) > locked {
		choices = append(choices, w.choice("remove", "wizard.review.remove"))
	}
	choices = append(choices, w.choice("quit", "wizard.quit"))
	key, err := w.Ask.Choose(w.Locale.T("wizard.review.next"), choices)
	if err != nil {
		return 0, err
	}
	switch key {
	case "generate":
		if d.Count(draft.ExpectInvalid) == 0 {
			w.line("wizard.review.required")
			return stateReview, w.addCases(ctx, d, draft.ExpectInvalid)
		}
		return stateGenerate, nil
	case "spec":
		if d.Revision != nil {
			return stateReview, w.appendSpec(d)
		}
		return stateReview, w.askSpec(d)
	case "purpose":
		return stateReview, w.askPurpose(d)
	case "bad":
		return stateReview, w.addCases(ctx, d, draft.ExpectInvalid)
	case "good":
		return stateReview, w.addCases(ctx, d, draft.ExpectValid)
	case "ai_bad":
		return stateReview, w.suggestCases(ctx, d, draft.ExpectInvalid)
	case "ai_good":
		return stateReview, w.suggestCases(ctx, d, draft.ExpectValid)
	case "remove":
		return stateReview, w.removeCase(d)
	default:
		return 0, ErrAborted
	}
}

// AskRepairHint 只在本轮流水线仍可使用原有用例和候选规则时调用。
func (w *Wizard) AskRepairHint() (string, error) {
	return w.Ask.Text(ask.Text{
		Title:     w.Locale.T("wizard.repair.title"),
		Hint:      w.Locale.T("wizard.repair.hint"),
		Multiline: true,
	})
}

func (w *Wizard) generate(ctx context.Context, d *draft.Draft) (state, error) {
	res, err := w.Generate(ctx, w.language, *d)
	if err == nil {
		d.Result = res
		if d.Revision != nil {
			d.Revision.RuleYAML = res.RuleYAML
		}
		if err := w.Store.Save(d); err != nil {
			return 0, err
		}
		w.showResult(d)
		return stateResult, nil
	}
	if ctx.Err() != nil || errors.Is(err, ask.ErrCanceled) {
		return 0, ask.ErrCanceled
	}
	var unexpressible *stages.UnexpressibleError
	var exhausted *pipeline.RepairExhaustedError
	var choices []ask.Choice
	w.printf("\n")
	switch {
	case errors.As(err, &unexpressible):
		w.line("wizard.generate.unexpressible", i18n.Data{"Reason": unexpressible.Reason})
		choices = []ask.Choice{w.choice("spec", "wizard.review.spec")}
	case errors.As(err, &exhausted):
		w.printf("%s\n", w.Locale.Error(err))
		choices = []ask.Choice{w.choice("review", "wizard.back_to_review"), w.choice("generate", "wizard.generate.again")}
	default:
		w.line("wizard.generate.failed", i18n.Data{"Err": w.Locale.Error(err)})
		choices = []ask.Choice{w.choice("generate", "wizard.generate.retry"), w.choice("review", "wizard.back_to_review")}
	}
	choices = append(choices, w.choice("quit", "wizard.quit"))
	key, cerr := w.Ask.Choose(w.Locale.T("wizard.generate.choose"), choices)
	if cerr != nil {
		return 0, cerr
	}
	switch key {
	case "spec":
		return stateReview, w.askSpec(d)
	case "review":
		return stateReview, nil
	case "generate":
		return stateGenerate, nil
	default:
		return 0, err
	}
}

func (w *Wizard) resultMenu(d *draft.Draft) (state, error) {
	choices := []ask.Choice{
		w.choice("save", "wizard.result.save"),
		w.choice("review", "wizard.back_to_review"),
	}
	if d.Revision == nil {
		choices = append(choices, w.choice("refine", "wizard.result.refine"))
	} else if d.Revision.Dir != "" {
		choices = append(choices, w.choice("diff", "wizard.result.diff"))
	}
	choices = append(choices, w.choice("quit", "wizard.quit"))
	key, err := w.Ask.Choose(w.Locale.T("wizard.result.next"), choices)
	if err != nil {
		return 0, err
	}
	switch key {
	case "save":
		return stateSave, nil
	case "refine":
		return stateReview, w.beginRevision(d)
	case "diff":
		return stateResult, w.showChanges(d)
	case "review":
		return stateReview, nil
	default:
		return 0, ErrAborted
	}
}

func (w *Wizard) printSummary(d *draft.Draft) {
	summary := func(text string) string {
		if strings.TrimSpace(text) == "" {
			return w.Locale.T("wizard.summary.missing")
		}
		return firstLine(text, 60)
	}
	w.line("wizard.summary", i18n.Data{
		"ID": d.ID, "Language": d.Language, "Spec": summary(d.Spec), "Purpose": summary(d.Purpose),
		"Invalid": d.Count(draft.ExpectInvalid), "Valid": d.Count(draft.ExpectValid),
	})
}

func (w *Wizard) showResult(d *draft.Draft) {
	w.printf("\n# rule.yml\n%s\n# test.yml\n%s\n# spec.md\n%s",
		d.Result.RuleYAML, d.Result.TestsYAML, d.Document().Markdown())
}

func (w *Wizard) printf(format string, args ...any) {
	fmt.Fprintf(w.Out, format, args...)
}

func (w *Wizard) line(id string, data ...i18n.Data) {
	fmt.Fprintln(w.Out, w.Locale.T(id, data...))
}

func (w *Wizard) choice(key, id string) ask.Choice {
	return ask.Choice{Key: key, Label: w.Locale.T(id)}
}

func firstLine(s string, limit int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	r := []rune(strings.TrimSpace(lines[0]))
	out := string(r)
	if len(r) > limit {
		out = string(r[:limit]) + "…"
	}
	if len(lines) > 1 {
		out += " …"
	}
	return out
}
