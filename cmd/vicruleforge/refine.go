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
		Use:   "refine " + l.T("cmd.rule_name"),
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
	flags.BoolVar(&o.overwrite, "overwrite", false, l.T("cmd.refine.overwrite"))
	flags.IntVar(&o.maxRepair, "max-repair", 3, l.T("cmd.refine.max_repair"))
	flags.StringVar(&o.model, "model", "", l.T("cmd.refine.model"))
	return cmd
}

func validateRefineOptions(o newOptions) error {
	if o.overwrite && (!o.yes || strings.TrimSpace(o.output) == "") {
		return i18n.NewError("cmd.refine.overwrite_requires_output")
	}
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

func runRefine(cmd *cobra.Command, id string, o newOptions) error {
	if !rule.ValidID(id) {
		return i18n.NewError("cmd.invalid_id", i18n.Data{"ID": id})
	}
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
	var d *draft.Draft
	if o.yes {
		d, err = draft.LoadPrimary(bundlesDir(layout.Dir), id)
		if err != nil {
			return err
		}
		if draftStore(layout.Dir).Exists(id) {
			return i18n.NewError("cmd.refine.conflict", i18n.Data{"ID": id})
		}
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
		return w.Refine(ctx, id)
	}
	dir := d.Revision.Dir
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
