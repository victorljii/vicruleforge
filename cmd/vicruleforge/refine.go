package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/rule"
)

func newRefineCmd() *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "refine <规则名或规则包目录>",
		Short: "根据漏报、误报和补充规范迭代已有规则包",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRefine(cmd, args[0], o)
		},
	}
	flags := cmd.Flags()
	flags.BoolVar(&o.yes, "yes", false, "非交互：验证通过后更新指定的规则包")
	flags.StringArrayVar(&o.bad, "bad", nil, "追加漏报用例文件（配合 --yes，可重复）")
	flags.StringArrayVar(&o.good, "good", nil, "追加误报用例文件（配合 --yes，可重复）")
	flags.StringVar(&o.spec, "spec", "", "追加规范，检查范围的变化请同时提供新用例（配合 --yes）")
	flags.StringVar(&o.severity, "severity", "", "修改严重级别（配合 --yes）")
	flags.StringVarP(&o.output, "output", "o", "", "额外保存一份到 <目录>/<规则名>/")
	flags.IntVar(&o.maxRepair, "max-repair", 3, "最大增量修复轮数，0 表示仅本地验证")
	flags.StringVar(&o.model, "model", "", "修复模型名")
	return cmd
}

func validateRefineOptions(o newOptions) error {
	if o.maxRepair < 0 || o.severity != "" && !rule.ValidSeverity(o.severity) {
		return errors.New("--max-repair 必须非负，--severity 必须为 error、warning、info 或 hint")
	}
	changed := len(o.bad)+len(o.good) > 0 || strings.TrimSpace(o.spec) != "" || o.severity != ""
	if !o.yes && (changed || !stdinIsTerminal()) {
		return errors.New("非交互迭代或传入用例、规范、严重级别时，请使用 --yes 确认更新原包")
	}
	if o.yes && !changed {
		return errors.New("请用 --bad、--good、--spec 或 --severity 指定改进内容")
	}
	return nil
}

func loadRefineDraft(dataDir, target string) (*draft.Draft, error) {
	dir := target
	if rule.ValidID(target) {
		dir = filepath.Join(bundlesDir(dataDir), target)
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	src, err := bundle.Load(dir)
	if err != nil {
		return nil, fmt.Errorf("读取规则包 %s 失败：%w", dir, err)
	}
	d, err := draft.ForRefine(dir, src)
	if err != nil {
		return nil, err
	}
	if rule.ValidID(target) && d.ID != target {
		return nil, fmt.Errorf("目录名 %s 和规则名 %s 不一致", target, d.ID)
	}
	return d, nil
}

func runRefine(cmd *cobra.Command, target string, o newOptions) error {
	if err := validateRefineOptions(o); err != nil {
		return err
	}
	stderr := cmd.ErrOrStderr()
	layout, err := resolveHome(stderr)
	if err != nil {
		return err
	}
	d, err := loadRefineDraft(layout.Dir, target)
	if err != nil {
		return err
	}
	dir := d.Revision.Dir
	if o.yes && draftStore(layout.Dir).Exists(d.ID) {
		return fmt.Errorf("已有同名草稿 %s，请先完成或删除草稿", d.ID)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	var cfg llmConfig
	if o.maxRepair > 0 {
		cfg, err = loadLLMConfig(o.model, modelFiles(cwd, layout), os.Getenv)
		if err != nil {
			return fmt.Errorf("%w；可用 --max-repair 0 仅在本地验证", err)
		}
	}
	ag, err := astgrep.Find()
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if _, err := ag.CheckVersion(ctx); err != nil {
		return err
	}
	languages := languageRegistry(ctx, &astgrep.Runner{Bin: ag.Bin})
	f := &forge{cfg: cfg, ag: ag, runsDir: filepath.Join(layout.Dir, "runs"), stderr: stderr}
	if !o.yes {
		w := interactiveWizard(f, languages, layout.Dir, cwd, o, stderr)
		if o.maxRepair == 0 {
			w.Suggest = nil
		}
		return w.Refine(ctx, dir)
	}
	l, err := languages.Get(d.Language)
	if err != nil {
		return err
	}
	if err := applyRefineOptions(d, cwd, o); err != nil {
		return err
	}
	res, err := f.generate(ctx, l, *d, o.maxRepair)
	if err != nil {
		return err
	}
	b := bundle.Bundle{Spec: d.Spec, RuleYAML: res.RuleYAML, TestsYAML: res.TestsYAML}
	if err := d.Revision.CheckSource(); err != nil {
		return err
	}
	if err := b.Save(dir, true); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "已更新规则包：", dir)
	return saveExtraCopy(b, d.ID, dir, o, stderr)
}

func applyRefineOptions(d *draft.Draft, cwd string, o newOptions) error {
	bad, err := readFiles(o.bad)
	if err != nil {
		return err
	}
	good, err := readFiles(o.good)
	if err != nil {
		return err
	}
	d.Cases = append(d.Cases, seedCases(cwd, draft.ExpectInvalid, bad)...)
	d.Cases = append(d.Cases, seedCases(cwd, draft.ExpectValid, good)...)
	d.AppendSpec(o.spec)
	if o.severity != "" {
		d.Severity = o.severity
	}
	return nil
}
