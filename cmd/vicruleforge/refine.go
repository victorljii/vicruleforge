package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

func newRefineCmd(l i18n.Locale) *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "refine " + l.T("cmd.rule_target"),
		Short: l.T("cmd.refine.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.prepareSpec(cmd); err != nil {
				return err
			}
			return runRefine(cmd, args[0], o)
		},
	}
	flags := cmd.Flags()
	flags.BoolVar(&o.yes, "yes", false, l.T("cmd.refine.yes"))
	flags.StringArrayVar(&o.bad, "bad", nil, l.T("cmd.refine.bad"))
	flags.StringArrayVar(&o.good, "good", nil, l.T("cmd.refine.good"))
	flags.StringVar(&o.spec, "spec", "", l.T("cmd.refine.spec"))
	flags.StringVar(&o.purpose, "purpose", "", l.T("cmd.refine.purpose"))
	flags.StringVar(&o.severity, "severity", "", l.T("cmd.refine.severity"))
	flags.StringVarP(&o.output, "output", "o", "", l.T("cmd.output"))
	flags.IntVar(&o.maxRepair, "max-repair", 3, l.T("cmd.refine.max_repair"))
	flags.StringVar(&o.model, "model", "", l.T("cmd.refine.model"))
	return cmd
}

func validateRefineOptions(o newOptions) error {
	if o.maxRepair < 0 || o.severity != "" && !rule.ValidSeverity(o.severity) {
		return i18n.NewError("cmd.refine.invalid_options")
	}
	changed := len(o.bad)+len(o.good) > 0 || strings.TrimSpace(o.spec) != "" || o.purposeSet || o.severity != ""
	if !o.yes && (changed || !stdinIsTerminal()) {
		return i18n.NewError("cmd.refine.confirm")
	}
	if o.yes && !changed {
		return i18n.NewError("cmd.refine.no_changes")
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
		return nil, i18n.Wrap(err, "cmd.bundle.read", i18n.Data{"Dir": dir})
	}
	d, err := draft.ForRefine(dir, src)
	if err != nil {
		return nil, err
	}
	if rule.ValidID(target) && d.ID != target {
		return nil, i18n.NewError("cmd.refine.mismatch", i18n.Data{"Name": target, "ID": d.ID})
	}
	return d, nil
}

func runRefine(cmd *cobra.Command, target string, o newOptions) error {
	if err := validateRefineOptions(o); err != nil {
		return err
	}
	stderr := cmd.ErrOrStderr()
	ctx := cmd.Context()
	locale := i18n.From(ctx)
	layout, err := resolveHome(stderr, locale)
	if err != nil {
		return err
	}
	d, err := loadRefineDraft(layout.Dir, target)
	if err != nil {
		return err
	}
	dir := d.Revision.Dir
	if o.yes && draftStore(layout.Dir).Exists(d.ID) {
		return i18n.NewError("cmd.refine.conflict", i18n.Data{"ID": d.ID})
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	var cfg llmConfig
	if o.maxRepair > 0 {
		cfg, err = loadLLMConfig(o.model, modelFiles(cwd, layout), os.Getenv)
		if err != nil {
			return i18n.Wrap(err, "cmd.refine.local_only")
		}
	}
	ag, err := astgrep.Find()
	if err != nil {
		return err
	}
	if _, err := ag.CheckVersion(ctx); err != nil {
		return err
	}
	languages := languageRegistry(ctx, &astgrep.Runner{Bin: ag.Bin})
	f := &forge{cfg: cfg, ag: ag, runsDir: filepath.Join(layout.Dir, "runs"), stderr: stderr}
	if !o.yes {
		w := interactiveWizard(f, languages, layout.Dir, cwd, o, stderr, locale)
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
	b := bundle.Bundle{Spec: d.Document().Markdown(), RuleYAML: res.RuleYAML, TestsYAML: res.TestsYAML}
	if err := d.Revision.CheckSource(); err != nil {
		return err
	}
	if err := b.Save(dir, true); err != nil {
		return err
	}
	fmt.Fprintln(stderr, locale.T("cmd.refine.updated", i18n.Data{"Dir": dir}))
	return saveExtraCopy(b, d.ID, dir, o, stderr, locale)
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
	if o.purposeSet {
		d.Purpose = o.purpose
	}
	if o.severity != "" {
		d.Severity = o.severity
	}
	return nil
}
