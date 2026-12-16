// Package wizard 引导用户一步步完成一条规则：规范、违规用例、合规用例、生成、保存。
// 它只通过 ask.Prompter 和用户交互，每完成一步就把草稿落盘。
package wizard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

// ErrAborted 表示用户中途退出，草稿已经保存。
var ErrAborted = errors.New("已中止，草稿已保存")

// Seed 是命令行上已经给出的信息，只用于新建的草稿。
type Seed struct {
	// Language 为空时，继续已有草稿沿用原语言，新建使用默认语言。
	Language string
	Spec     string
	Severity string
	Bad      []draft.Case
	Good     []draft.Case
}

func (s Seed) empty() bool {
	return s.Spec == "" && len(s.Bad) == 0 && len(s.Good) == 0
}

// Generator 跑一次流水线，返回通过测试的规则和测试文件。
type Generator func(ctx context.Context, l lang.Language, d draft.Draft) (*draft.Result, error)

// Wizard 按步骤收集规范与用例，生成规则并写入用户选择的目录。
type Wizard struct {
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

// Run 打开或新建名为 id 的草稿，补齐缺失步骤后生成并保存。
func (w Wizard) Run(ctx context.Context, id string, seed Seed) error {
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
		if d.Revision != nil && d.Revision.Dir != "" {
			w.printf("\n草稿已保存，下次运行 vicruleforge refine \"%s\" 继续。\n", d.Revision.Dir)
		} else {
			w.printf("\n草稿已保存，下次运行 vicruleforge new %s 继续。\n", d.ID)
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
		w.printf("草稿文件已损坏，已改名为 %s，重新开始。\n", bak)
		return w.create(id, seed)
	case err != nil:
		return nil, err
	}
	if d.Revision != nil && d.Revision.Dir != "" {
		return nil, fmt.Errorf("已有迭代草稿，请运行 vicruleforge refine \"%s\" 继续", d.Revision.Dir)
	}
	if d.Language == "" {
		d.Language = lang.DefaultID
	}
	w.printf("已有草稿 %s，更新于 %s：\n", id, d.UpdatedAt.Format("2006-01-02 15:04"))
	w.printSummary(d)
	choices := []ask.Choice{
		{Key: "continue", Label: "继续这份草稿"},
		{Key: "rename", Label: "换个名字新建"},
		{Key: "overwrite", Label: "覆盖已有草稿，重新开始"},
	}
	if seed.Language != "" && seed.Language != d.Language {
		w.printf("草稿语言 %s 与 --lang %s 不一致。可换名新建或覆盖；如需继续原稿，请省略 --lang。\n", d.Language, seed.Language)
		choices[0] = ask.Choice{Key: "cancel", Label: "退出（保留原草稿）"}
	}
	for {
		key, err := w.Ask.Choose("怎么处理这份草稿？", choices)
		if err != nil {
			return nil, err
		}
		switch key {
		case "cancel":
			return d, ErrAborted
		case "continue":
			if !seed.empty() {
				w.printf("继续已有草稿，命令行给的 --spec、--bad、--good 已忽略。\n")
			}
			return d, nil
		case "rename":
			return w.createWithNewName(seed)
		case "overwrite":
			fresh := seed.draft(id)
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

func (w *Wizard) confirmOverwrite(d *draft.Draft) (bool, error) {
	if d.Spec == "" {
		w.printf("提交新规范后才会覆盖原稿，之前按 Ctrl+C 可保留原稿。\n")
	} else {
		w.printf("已指定 --spec，确认后会立即覆盖原稿。\n")
	}
	w.printf("覆盖会清空旧规范、用例和生成结果。\n")
	key, err := w.Ask.Choose(fmt.Sprintf("确认覆盖草稿 %s（目标语言：%s）？", d.ID, d.Language), []ask.Choice{
		{Key: "cancel", Label: "取消，返回上一步"},
		{Key: "overwrite", Label: "确认覆盖"},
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
		w.printf("未覆盖，已保留原草稿 %s。\n", d.ID)
		return nil, err
	}
	return d, nil
}

func (w *Wizard) createWithNewName(seed Seed) (*draft.Draft, error) {
	newID, err := w.Ask.Text(ask.Text{
		Title: "新的规则名",
		Hint:  "只能包含小写字母、数字和连字符",
		Validate: func(v string) error {
			v = strings.TrimSpace(v)
			if !rule.ValidID(v) {
				return fmt.Errorf("规则名 %q 只能包含小写字母、数字和连字符，且以字母或数字开头", v)
			}
			if w.Store.Exists(v) {
				return fmt.Errorf("草稿 %s 也已存在，换一个名字", v)
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return w.create(strings.TrimSpace(newID), seed)
}

func (s Seed) draft(id string) *draft.Draft {
	if s.Language == "" {
		s.Language = lang.DefaultID
	}
	d := &draft.Draft{ID: id, Language: s.Language, Spec: strings.TrimSpace(s.Spec), Severity: s.Severity}
	d.Cases = append(append(d.Cases, s.Bad...), s.Good...)
	return d
}

func (w *Wizard) create(id string, seed Seed) (*draft.Draft, error) {
	d := seed.draft(id)
	if err := w.Store.Save(d); err != nil {
		return nil, err
	}
	return d, nil
}

// fill 补齐草稿里缺的步骤，然后进入复核和生成的循环。
func (w *Wizard) fill(ctx context.Context, d *draft.Draft) error {
	if strings.TrimSpace(d.Spec) == "" {
		if err := w.askSpec(d); err != nil {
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
			w.printf("合规用例用来检查规则会不会误报你关心的写法，可以不给。\n")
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
		Title:     "这条规则要检查什么？",
		Hint:      "目标语言：" + d.Language + "。用一两句话描述约定。回车提交，Alt+Enter 换行",
		Default:   d.Spec,
		Multiline: true,
		Validate: func(v string) error {
			if strings.TrimSpace(v) == "" {
				return errors.New("规范不能为空")
			}
			return nil
		},
	})
	if err != nil {
		return err
	}
	d.Spec = strings.TrimSpace(v)
	return w.changed(d)
}

// changed 在规范或用例变化后清掉缓存的结果并落盘。
func (w *Wizard) changed(d *draft.Draft) error {
	d.Result = nil
	return w.Store.Save(d)
}

func (w *Wizard) review(ctx context.Context, d *draft.Draft) (state, error) {
	w.printf("\n")
	w.printSummary(d)
	choices := []ask.Choice{
		{Key: "generate", Label: "生成规则"},
		{Key: "spec", Label: "修改规范"},
		{Key: "bad", Label: "添加违规用例"},
		{Key: "good", Label: "添加合规用例"},
	}
	locked := 0
	if d.Revision != nil {
		locked = d.Revision.LockedCases
		choices = []ask.Choice{
			{Key: "bad", Label: "反馈漏报（添加违规用例）"},
			{Key: "good", Label: "反馈误报（添加合规用例）"},
			{Key: "spec", Label: "补充规范"},
			{Key: "generate", Label: "验证并改进当前规则"},
		}
	}
	if w.Suggest != nil {
		choices = append(choices,
			ask.Choice{Key: "ai_bad", Label: "让 AI 生成违规用例"},
			ask.Choice{Key: "ai_good", Label: "让 AI 生成合规用例"},
		)
	}
	if len(d.Cases) > locked {
		choices = append(choices, ask.Choice{Key: "remove", Label: "删除用例"})
	}
	choices = append(choices, ask.Choice{Key: "quit", Label: "退出（保留草稿）"})
	key, err := w.Ask.Choose("下一步做什么？", choices)
	if err != nil {
		return 0, err
	}
	switch key {
	case "generate":
		if d.Count(draft.ExpectInvalid) == 0 {
			w.printf("至少需要一条违规用例才能生成。\n")
			return stateReview, w.addCases(ctx, d, draft.ExpectInvalid)
		}
		return stateGenerate, nil
	case "spec":
		if d.Revision != nil {
			return stateReview, w.appendSpec(d)
		}
		return stateReview, w.askSpec(d)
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
	if ctx.Err() != nil {
		return 0, ask.ErrCanceled
	}
	var unexpressible *stages.UnexpressibleError
	var exhausted *pipeline.RepairExhaustedError
	var choices []ask.Choice
	switch {
	case errors.As(err, &unexpressible):
		w.printf("\n分诊认为这条规范不能写成 AST 规则：%s\n", unexpressible.Reason)
		choices = []ask.Choice{{Key: "spec", Label: "修改规范"}}
	case errors.As(err, &exhausted):
		w.printf("\n%v\n", err)
		choices = []ask.Choice{{Key: "review", Label: "返回修改"}, {Key: "generate", Label: "重新生成"}}
	default:
		w.printf("\n生成失败：%v\n", err)
		choices = []ask.Choice{{Key: "generate", Label: "重试"}, {Key: "review", Label: "返回修改"}}
	}
	choices = append(choices, ask.Choice{Key: "quit", Label: "退出（保留草稿）"})
	key, cerr := w.Ask.Choose("怎么处理？", choices)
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
		{Key: "save", Label: "保存规则包（rule.yml、test.yml、spec.md）"},
		{Key: "review", Label: "返回修改"},
	}
	if d.Revision == nil {
		choices = append(choices, ask.Choice{Key: "refine", Label: "基于当前规则继续改进"})
	} else if d.Revision.Dir != "" {
		choices = append(choices, ask.Choice{Key: "diff", Label: "查看与原规则包的差异"})
	}
	choices = append(choices, ask.Choice{Key: "quit", Label: "退出（保留草稿）"})
	key, err := w.Ask.Choose("规则已通过测试，下一步？", choices)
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
	spec := "（未填写）"
	if s := strings.TrimSpace(d.Spec); s != "" {
		spec = firstLine(s, 60)
	}
	w.printf("  规则名：%s\n  目标语言：%s\n  规范：%s\n  用例：违规 %d 条，合规 %d 条\n",
		d.ID, d.Language, spec, d.Count(draft.ExpectInvalid), d.Count(draft.ExpectValid))
}

func (w *Wizard) showResult(d *draft.Draft) {
	w.printf("\n# rule.yml\n%s\n# test.yml\n%s\n# spec.md\n%s\n", d.Result.RuleYAML, d.Result.TestsYAML, d.Spec)
}

func (w *Wizard) printf(format string, args ...any) {
	fmt.Fprintf(w.Out, format, args...)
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
