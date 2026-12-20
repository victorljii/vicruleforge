package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/tui"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

type exportOptions struct {
	output, ruleDir, testDir string
	overwrite                bool
}

func (o *exportOptions) command(l i18n.Locale) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export " + l.T("cmd.rule_name"),
		Short: l.T("cmd.export.short"),
		Args:  cobra.ExactArgs(1),
	}
	f := cmd.Flags()
	f.StringVarP(&o.output, "output", "o", "", l.T("cmd.export.output"))
	f.StringVar(&o.ruleDir, "rule-dir", "", l.T("cmd.export.rule_dir"))
	f.StringVar(&o.testDir, "test-dir", "", l.T("cmd.export.test_dir"))
	f.BoolVar(&o.overwrite, "overwrite", false, l.T("cmd.export.overwrite"))
	cmd.PreRunE = func(_ *cobra.Command, _ []string) error {
		if f.Changed("rule-dir") || f.Changed("test-dir") {
			if f.Changed("output") || strings.TrimSpace(o.ruleDir) == "" || strings.TrimSpace(o.testDir) == "" {
				return i18n.NewError("cmd.export.required")
			}
		} else if strings.TrimSpace(o.output) == "" {
			return i18n.NewError("cmd.export.required")
		}
		return nil
	}
	return cmd
}

func (o exportOptions) exportBundle(cmd *cobra.Command, b bundle.Bundle, id, primary string) error {
	l := i18n.From(cmd.Context())
	stderr := cmd.ErrOrStderr()
	var prompt ask.Prompter
	if !o.overwrite && stdinIsTerminal() {
		prompt = tui.Terminal{In: cmd.InOrStdin(), Out: stderr, Locale: l}
	}
	if o.output != "" {
		return writeCopy(b, id, primary, o.output, o.overwrite, prompt, stderr, l)
	}

	paths, err := b.ExportProject(primary, o.ruleDir, o.testDir, o.overwrite)
	data := i18n.Data{"Rule": paths.Rule, "Test": paths.Test}
	if err == os.ErrExist {
		if prompt == nil {
			return i18n.NewError("cmd.export.project_exists", data)
		}
		key, err := prompt.Choose(l.T("cmd.export.project_confirm", data), []ask.Choice{
			{Key: "cancel", Label: l.T("cmd.export.cancel")},
			{Key: "overwrite", Label: l.T("wizard.confirm_overwrite")},
		})
		if errors.Is(err, ask.ErrCanceled) || err == nil && key != "overwrite" {
			fmt.Fprintln(stderr, l.T("cmd.export.canceled"))
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := b.ExportProject(primary, o.ruleDir, o.testDir, true); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	fmt.Fprintln(stderr, l.T("cmd.export.project_saved", data))
	return nil
}

// writeCopy 只负责发布副本；非交互 new/refine 不提供确认提示。
func writeCopy(b bundle.Bundle, id, primary, output string, overwrite bool, prompt ask.Prompter, stderr io.Writer, l i18n.Locale) error {
	dir, err := bundle.CopyDir(primary, output, id)
	if err != nil {
		return err
	}
	if dir == "" {
		fmt.Fprintln(stderr, l.T("wizard.save.same"))
		return nil
	}
	err = b.Save(dir, overwrite)
	if !overwrite && errors.Is(err, os.ErrExist) {
		if prompt == nil {
			return i18n.Wrap(err, "cmd.export.exists")
		}
		if err := wizard.ConfirmOverwrite(prompt, l, dir); err != nil {
			if errors.Is(err, ask.ErrCanceled) {
				fmt.Fprintln(stderr, l.T("wizard.save.canceled"))
				return nil
			}
			return err
		}
		err = b.Save(dir, true)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(stderr, l.T("cmd.copy.saved", i18n.Data{"Dir": dir}))
	return nil
}
