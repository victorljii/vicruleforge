package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/lang/jvm"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
	"github.com/victorljii/vicruleforge/internal/tui"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

// stdinIsTerminal 在测试里被替换，决定缺信息时能否进入交互向导。
var stdinIsTerminal = func() bool { return tui.IsTerminal(os.Stdin) }

type newOptions struct {
	language   string
	spec       string
	purpose    string
	purposeSet bool
	bad        []string
	good       []string
	yes        bool
	severity   string
	model      string
	maxRepair  int
	output     string
	overwrite  bool
}

func (o *newOptions) prepareSpec(cmd *cobra.Command) error {
	// 显式传入空值表示新建时跳过、迭代时清除；省略参数则沿用原值。
	o.purposeSet = cmd.Flags().Changed("purpose")
	if err := bundle.ValidateSpecText(o.spec); err != nil {
		return err
	}
	if err := bundle.ValidateSpecText(o.purpose); err != nil {
		return err
	}
	o.purpose = strings.TrimSpace(o.purpose)
	o.spec = strings.TrimSpace(o.spec)
	return nil
}

func newNewCmd(stdout, stderr io.Writer, l i18n.Locale) *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "new " + l.T("cmd.rule_name"),
		Short: l.T("cmd.new.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.prepareSpec(cmd); err != nil {
				return err
			}
			return runNew(cmd.Context(), args[0], o, stdout, stderr)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.language, "lang", "", l.T("cmd.new.lang"))
	f.StringVar(&o.spec, "spec", "", l.T("cmd.new.spec"))
	f.StringVar(&o.purpose, "purpose", "", l.T("cmd.new.purpose"))
	f.StringArrayVar(&o.bad, "bad", nil, l.T("cmd.new.bad"))
	f.StringArrayVar(&o.good, "good", nil, l.T("cmd.new.good"))
	f.BoolVar(&o.yes, "yes", false, l.T("cmd.new.yes"))
	f.StringVarP(&o.output, "output", "o", "", l.T("cmd.output"))
	f.BoolVar(&o.overwrite, "overwrite", false, l.T("cmd.new.overwrite"))
	f.StringVar(&o.severity, "severity", "", l.T("cmd.new.severity"))
	f.IntVar(&o.maxRepair, "max-repair", 3, l.T("cmd.new.max_repair"))
	f.StringVar(&o.model, "model", "", l.T("cmd.new.model"))
	return cmd
}

type llmRecord struct {
	Request    llm.Request  `json:"request"`
	Response   llm.Response `json:"response"`
	Error      string       `json:"error,omitempty"`
	DurationMS int64        `json:"duration_ms"`
}

func runNew(ctx context.Context, id string, o newOptions, stdout, stderr io.Writer) error {
	if o.maxRepair < 0 {
		return i18n.NewError("cmd.new.negative_repair")
	}
	if !rule.ValidID(id) {
		return i18n.NewError("cmd.new.invalid_id", i18n.Data{"ID": id})
	}
	if o.severity != "" && !rule.ValidSeverity(o.severity) {
		return i18n.NewError("cmd.new.invalid_severity", i18n.Data{"Severity": o.severity})
	}
	if o.yes && strings.TrimSpace(o.spec) == "" {
		return i18n.NewError("cmd.new.spec_required")
	}
	var syntax astgrep.Runner
	languages := languageRegistry(ctx, &syntax)
	o.language = strings.ToLower(strings.TrimSpace(o.language))
	target := o.language
	if target == "" {
		target = lang.DefaultID
	}
	l, err := languages.Get(target)
	if err != nil {
		return err
	}
	bad, err := readFiles(o.bad)
	if err != nil {
		return err
	}
	good, err := readFiles(o.good)
	if err != nil {
		return err
	}
	interactive := strings.TrimSpace(o.spec) == "" || (len(bad) == 0 && !o.yes)
	if interactive && !stdinIsTerminal() {
		return i18n.NewError("cmd.new.incomplete")
	}
	locale := i18n.From(ctx)
	layout, err := resolveHome(stderr, locale)
	if err != nil {
		return err
	}
	if !interactive && !o.overwrite {
		if err := checkNewDestination(filepath.Join(bundlesDir(layout.Dir), id)); err != nil {
			return err
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := loadLLMConfig(o.model, modelFiles(cwd, layout), os.Getenv)
	if err != nil {
		return err
	}
	ag, err := astgrep.Find()
	if err != nil {
		return err
	}
	if _, err := ag.CheckVersion(ctx); err != nil {
		return err
	}
	syntax.Bin = ag.Bin
	f := &forge{cfg: cfg, ag: ag, runsDir: filepath.Join(layout.Dir, "runs"), stderr: stderr}

	if !interactive {
		return runOnce(ctx, f, l, pipeline.Input{
			Spec: o.spec, Purpose: o.purpose, Bad: codes(bad), Good: codes(good),
			Overrides: stages.Overrides{RuleID: id, Severity: o.severity},
			MaxRepair: o.maxRepair,
		}, bundlesDir(layout.Dir), o, stdout, stderr)
	}
	w := interactiveWizard(f, languages, layout.Dir, cwd, o, stderr, locale)
	return w.Run(ctx, id, wizard.Seed{
		Language:   o.language,
		Spec:       o.spec,
		Purpose:    o.purpose,
		PurposeSet: o.purposeSet,
		Severity:   o.severity,
		Bad:        seedCases(cwd, draft.ExpectInvalid, bad),
		Good:       seedCases(cwd, draft.ExpectValid, good),
	})
}

func languageRegistry(ctx context.Context, syntax *astgrep.Runner) *lang.Registry {
	// 片段检查与流水线分开，避免向导后续编辑的内容写入上一次生成的运行记录。
	dump := func(id, src string) (string, error) { return syntax.DumpCST(ctx, id, src) }
	return lang.NewRegistry(golang.New(), jvm.NewJava(dump), jvm.NewKotlin(dump))
}

func modelFiles(cwd string, layout home.Layout) []string {
	files := configFiles(cwd, layout.Dir)
	if layout.LegacyDir != "" {
		if _, err := os.Stat(files[1]); errors.Is(err, os.ErrNotExist) {
			legacy := filepath.Join(layout.LegacyDir, homeConfigFileName)
			if _, err := os.Stat(legacy); !errors.Is(err, os.ErrNotExist) {
				files[1] = legacy
			}
		}
	}
	return files
}

func checkNewDestination(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return i18n.NewError("cmd.new.exists", i18n.Data{"Dir": dir})
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func interactiveWizard(f *forge, languages *lang.Registry, dataDir, cwd string, o newOptions, stderr io.Writer, locale i18n.Locale) *wizard.Wizard {
	w := &wizard.Wizard{
		Locale:     locale,
		Ask:        tui.Terminal{In: os.Stdin, Out: stderr, Base: cwd, Locale: locale},
		Store:      draftStore(dataDir),
		BundlesDir: bundlesDir(dataDir),
		ExtraDir:   o.output,
		Languages:  languages,
		Suggest:    f.suggest,
		Out:        stderr,
		Cwd:        cwd,
	}
	w.Generate = func(ctx context.Context, l lang.Language, d draft.Draft) (*draft.Result, error) {
		interactive := *f
		interactive.repairHint = w.AskRepairHint
		return interactive.generate(ctx, l, d, o.maxRepair)
	}
	return w
}

func (f *forge) generate(ctx context.Context, l lang.Language, d draft.Draft, limit int) (*draft.Result, error) {
	var original string
	if d.Revision != nil {
		original = d.Revision.RuleYAML
		if strings.TrimSpace(original) == "" {
			return nil, i18n.NewError("cmd.refine.missing_rule")
		}
	}
	res, err := f.run(ctx, l, pipeline.Input{
		Spec: d.Document().Convention(), Purpose: d.Purpose,
		Bad: d.Codes(draft.ExpectInvalid), Good: d.Codes(draft.ExpectValid),
		Overrides: stages.Overrides{RuleID: d.ID, Severity: d.Severity},
		MaxRepair: limit,
	}, original)
	if err != nil {
		return nil, err
	}
	if d.Revision != nil && d.Revision.Dir != "" {
		src, err := bundle.Load(d.Revision.Dir)
		if err != nil {
			return nil, err
		}
		res.TestsYAML, err = src.MergeTests(res.TestsYAML)
		if err != nil {
			return nil, err
		}
	}
	return &draft.Result{RuleYAML: res.RuleYAML, TestsYAML: res.TestsYAML}, nil
}

func runOnce(ctx context.Context, f *forge, l lang.Language, in pipeline.Input, root string, o newOptions, stdout, stderr io.Writer) error {
	locale := i18n.From(ctx)
	if len(in.Bad) == 0 {
		fmt.Fprintln(stderr, locale.T("cmd.new.no_bad"))
	}
	if len(in.Good) == 0 {
		fmt.Fprintln(stderr, locale.T("cmd.new.no_good"))
	}
	res, err := f.run(ctx, l, in, "")
	if err != nil {
		return err
	}
	doc := bundle.SpecDocument{Spec: in.Spec, Purpose: in.Purpose}
	b := bundle.Bundle{RuleYAML: res.RuleYAML, TestsYAML: res.TestsYAML, Spec: doc.Markdown()}
	dir := filepath.Join(root, res.RuleID)
	if err := b.Save(dir, o.overwrite); err != nil {
		return err
	}
	fmt.Fprintln(stderr, locale.T("cmd.new.saved", i18n.Data{"Dir": dir}))
	if err := saveExtraCopy(b, res.RuleID, dir, o, stderr, locale); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "# %s.yml\n%s\n", res.RuleID, res.RuleYAML); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "# %s-test.yml\n%s", res.RuleID, res.TestsYAML)
	return err
}

func saveExtraCopy(b bundle.Bundle, id, primary string, o newOptions, stderr io.Writer, l i18n.Locale) error {
	if o.output == "" {
		return nil
	}
	dir, err := bundle.CopyDir(primary, o.output, id)
	if err != nil {
		return i18n.Wrap(err, "cmd.copy.failed")
	}
	if dir == "" {
		return nil
	}
	if err := b.Save(dir, o.overwrite); err != nil {
		return i18n.Wrap(err, "cmd.copy.failed")
	}
	fmt.Fprintln(stderr, l.T("cmd.copy.saved", i18n.Data{"Dir": dir}))
	return nil
}

// forge 跑一次流水线，每次运行单独写一份运行记录。
type forge struct {
	cfg        llmConfig
	ag         *astgrep.Runner
	runsDir    string
	stderr     io.Writer
	repairHint func() (string, error)
}

// start 新建一份运行记录，返回把调用都记进去的模型客户端。
func (f *forge) start(id, action string, l i18n.Locale) (*runlog.Log, llm.Client, error) {
	log, err := runlog.CreateFor(f.runsDir, id, action, time.Now())
	if err != nil {
		return nil, nil, err
	}
	record := func(kind string, v any) {
		if err := log.Record(kind, v); err != nil {
			fmt.Fprintln(f.stderr, l.T("cmd.log.failed", i18n.Data{"Err": l.Error(err)}))
		}
	}
	f.ag.OnExec = func(e astgrep.Exec) { record("astgrep", e) }
	client := llm.Observe(llm.NewOpenAI(f.cfg.BaseURL, f.cfg.APIKey, f.cfg.Model),
		func(req llm.Request, resp llm.Response, err error, d time.Duration) {
			r := llmRecord{Request: req, Response: resp, DurationMS: d.Milliseconds()}
			if err != nil {
				r.Error = err.Error()
			}
			record("llm-"+req.Stage, r)
		})
	return log, client, nil
}

const suggestBatch = 4

func (f *forge) suggest(ctx context.Context, l lang.Language, req wizard.SuggestRequest) ([]wizard.Suggestion, error) {
	locale := i18n.From(ctx)
	_, client, err := f.start(req.ID, "suggest", locale)
	if err != nil {
		return nil, err
	}
	var existing []stages.Example
	for _, c := range req.Existing {
		existing = append(existing, stages.Example{Expect: stages.Expect(c.Expect), Code: c.Code})
	}
	sugs, warnings, err := stages.Suggest(ctx, &stages.Deps{LLM: client, Lang: l}, stages.SuggestInput{
		Spec: req.Spec, Purpose: req.Purpose, Expect: stages.Expect(req.Expect),
		Existing: existing, Hint: req.Hint, Count: suggestBatch,
	})
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		fmt.Fprintln(f.stderr, locale.T("cmd.suggest.note", i18n.Data{"Message": w}))
	}
	out := make([]wizard.Suggestion, 0, len(sugs))
	for _, s := range sugs {
		out = append(out, wizard.Suggestion{Title: s.Title, Code: s.Code})
	}
	return out, nil
}

func (f *forge) run(ctx context.Context, l lang.Language, in pipeline.Input, original string) (*pipeline.Result, error) {
	action := "new"
	if original != "" {
		action = "refine"
	}
	locale := i18n.From(ctx)
	log, client, err := f.start(in.Overrides.RuleID, action, locale)
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(f.stderr, locale.T("cmd.log.path", i18n.Data{"Dir": log.Dir()}))
	p := &pipeline.Pipeline{
		Deps:       &stages.Deps{LLM: client, AstGrep: f.ag, Lang: l},
		Log:        log,
		Progress:   f.stderr,
		RepairHint: f.repairHint,
	}
	var res *pipeline.Result
	if original == "" {
		res, err = p.Run(ctx, in)
	} else {
		res, err = p.Refine(ctx, in, original)
	}
	if err != nil {
		return nil, err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(f.stderr, locale.T("cmd.warning", i18n.Data{"Message": w}))
	}
	return res, nil
}

type sourceFile struct {
	path string
	code string
}

func readFiles(paths []string) ([]sourceFile, error) {
	var out []sourceFile
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, i18n.Wrap(err, "cmd.read_example")
		}
		out = append(out, sourceFile{path: p, code: string(b)})
	}
	return out, nil
}

func codes(files []sourceFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.code)
	}
	return out
}

func seedCases(cwd, expect string, files []sourceFile) []draft.Case {
	var out []draft.Case
	for _, f := range files {
		source := f.path
		if abs, err := filepath.Abs(f.path); err == nil {
			if rel, err := filepath.Rel(cwd, abs); err == nil && !strings.HasPrefix(rel, "..") {
				source = rel
			}
		}
		out = append(out, draft.Case{Expect: expect, Source: filepath.ToSlash(source), Code: f.code})
	}
	return out
}
