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
	language  string
	spec      string
	bad       []string
	good      []string
	yes       bool
	severity  string
	model     string
	maxRepair int
	output    string
	overwrite bool
}

func newNewCmd(stdout, stderr io.Writer) *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "new <规则名>",
		Short: "新建或继续一条规则：缺少的信息会在终端里逐步询问",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNew(cmd.Context(), args[0], o, stdout, stderr)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.language, "lang", "", "目标语言：go / java / kotlin，默认 go，继续草稿时沿用原语言")
	f.StringVar(&o.spec, "spec", "", "规范：这条规则要检查什么")
	f.StringArrayVar(&o.bad, "bad", nil, "违规示例文件，可多次指定")
	f.StringArrayVar(&o.good, "good", nil, "合规示例文件，可多次指定")
	f.BoolVar(&o.yes, "yes", false, "不进入交互向导，直接用 --spec 和已有示例生成")
	f.StringVarP(&o.output, "output", "o", "", "额外保存一份到 <目录>/<规则名>/")
	f.BoolVar(&o.overwrite, "overwrite", false, "允许非交互生成覆盖已有同名规则包（含额外副本）")
	f.StringVar(&o.severity, "severity", "", "error / warning / info / hint，默认由模型给出")
	f.IntVar(&o.maxRepair, "max-repair", 3, "修复阶段的最大轮数")
	f.StringVar(&o.model, "model", "", "模型名，默认读环境变量 VICRULEFORGE_MODEL")
	return cmd
}

type llmRecord struct {
	Request    llm.Request  `json:"request"`
	Response   llm.Response `json:"response"`
	Error      string       `json:"error,omitempty"`
	DurationMS int64        `json:"duration_ms"`
}

func runNew(ctx context.Context, id string, o newOptions, stdout, stderr io.Writer) error {
	if !rule.ValidID(id) {
		return fmt.Errorf("规则名 %q 只能包含小写字母、数字和连字符，且以字母或数字开头", id)
	}
	if o.severity != "" && !rule.ValidSeverity(o.severity) {
		return fmt.Errorf("--severity %q 必须是 error、warning、info、hint 之一", o.severity)
	}
	if o.yes && strings.TrimSpace(o.spec) == "" {
		return errors.New("--yes 需要同时给出 --spec")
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
		return errors.New("缺少 --spec 或 --bad：在终端里运行会进入交互向导；" +
			"非交互运行请给出 --spec 和至少一个 --bad，或者加 --yes")
	}
	layout, err := resolveHome(stderr)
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
			Spec: o.spec, Bad: codes(bad), Good: codes(good),
			Overrides: stages.Overrides{RuleID: id, Severity: o.severity},
			MaxRepair: o.maxRepair,
		}, bundlesDir(layout.Dir), o, stdout, stderr)
	}
	w := interactiveWizard(f, languages, layout.Dir, cwd, o, stderr)
	return w.Run(ctx, id, wizard.Seed{
		Language: o.language,
		Spec:     strings.TrimSpace(o.spec),
		Severity: o.severity,
		Bad:      seedCases(cwd, draft.ExpectInvalid, bad),
		Good:     seedCases(cwd, draft.ExpectValid, good),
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
		return fmt.Errorf("%s 已存在，可使用 refine 迭代或显式指定 --overwrite 覆盖", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func interactiveWizard(f *forge, languages *lang.Registry, dataDir, cwd string, o newOptions, stderr io.Writer) *wizard.Wizard {
	return &wizard.Wizard{
		Ask:        tui.Terminal{In: os.Stdin, Out: stderr, Base: cwd},
		Store:      draftStore(dataDir),
		BundlesDir: bundlesDir(dataDir),
		ExtraDir:   o.output,
		Languages:  languages,
		Generate: func(ctx context.Context, l lang.Language, d draft.Draft) (*draft.Result, error) {
			return f.generate(ctx, l, d, o.maxRepair)
		},
		Suggest: f.suggest,
		Out:     stderr,
		Cwd:     cwd,
	}
}

func (f *forge) generate(ctx context.Context, l lang.Language, d draft.Draft, limit int) (*draft.Result, error) {
	var original string
	if d.Revision != nil {
		original = d.Revision.RuleYAML
		if strings.TrimSpace(original) == "" {
			return nil, errors.New("迭代草稿缺少原规则")
		}
	}
	res, err := f.run(ctx, l, pipeline.Input{
		Spec: d.Spec, Bad: d.Codes(draft.ExpectInvalid), Good: d.Codes(draft.ExpectValid),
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
	if len(in.Bad) == 0 {
		fmt.Fprintln(stderr, "警告：没有提供违规示例（--bad），规则只能靠模型生成的用例验证，可信度更低。")
	}
	if len(in.Good) == 0 {
		fmt.Fprintln(stderr, "提示：没有提供合规示例（--good），无法检查规则会不会误报你关心的写法。")
	}
	res, err := f.run(ctx, l, in, "")
	if err != nil {
		return err
	}
	b := bundle.Bundle{RuleYAML: res.RuleYAML, TestsYAML: res.TestsYAML, Spec: in.Spec}
	dir := filepath.Join(root, res.RuleID)
	if err := b.Save(dir, o.overwrite); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "已保存规则包：", dir)
	if err := saveExtraCopy(b, res.RuleID, dir, o, stderr); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "# %s.yml\n%s\n", res.RuleID, res.RuleYAML); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "# %s-test.yml\n%s", res.RuleID, res.TestsYAML)
	return err
}

func saveExtraCopy(b bundle.Bundle, id, primary string, o newOptions, stderr io.Writer) error {
	if o.output == "" {
		return nil
	}
	dir, err := bundle.CopyDir(primary, o.output, id)
	if err != nil {
		return fmt.Errorf("主规则包已保存，额外副本保存失败：%w", err)
	}
	if dir == "" {
		return nil
	}
	if err := b.Save(dir, o.overwrite); err != nil {
		return fmt.Errorf("主规则包已保存，额外副本保存失败：%w", err)
	}
	fmt.Fprintln(stderr, "已保存额外副本：", dir)
	return nil
}

// forge 跑一次流水线，每次运行单独写一份运行记录。
type forge struct {
	cfg     llmConfig
	ag      *astgrep.Runner
	runsDir string
	stderr  io.Writer
}

// start 新建一份运行记录，返回把调用都记进去的模型客户端。
func (f *forge) start(id, action string) (*runlog.Log, llm.Client, error) {
	log, err := runlog.CreateFor(f.runsDir, id, action, time.Now())
	if err != nil {
		return nil, nil, err
	}
	record := func(kind string, v any) { warnRunLogWrite(f.stderr, log, kind, v) }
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
	_, client, err := f.start(req.ID, "suggest")
	if err != nil {
		return nil, err
	}
	var existing []stages.Example
	for _, c := range req.Existing {
		existing = append(existing, stages.Example{Expect: stages.Expect(c.Expect), Code: c.Code})
	}
	sugs, warnings, err := stages.Suggest(ctx, &stages.Deps{LLM: client, Lang: l}, stages.SuggestInput{
		Spec: req.Spec, Expect: stages.Expect(req.Expect), Existing: existing, Hint: req.Hint, Count: suggestBatch,
	})
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		fmt.Fprintln(f.stderr, "提示：", w)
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
	log, client, err := f.start(in.Overrides.RuleID, action)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(f.stderr, "运行记录：%s\n", log.Dir())
	p := &pipeline.Pipeline{
		Deps:     &stages.Deps{LLM: client, AstGrep: f.ag, Lang: l},
		Log:      log,
		Progress: f.stderr,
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
		fmt.Fprintln(f.stderr, "警告：", w)
	}
	return res, nil
}

func warnRunLogWrite(stderr io.Writer, log *runlog.Log, kind string, v any) {
	if err := log.Record(kind, v); err != nil {
		fmt.Fprintf(stderr, "警告：写运行记录失败：%s\n", err)
	}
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
			return nil, fmt.Errorf("读取示例文件失败：%w", err)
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
