package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/tui"
)

func resolveHome(stderr io.Writer, l i18n.Locale) (home.Layout, error) {
	layout, err := home.Resolve(os.Getenv)
	if notice := layout.LocalizedNotice(l); err == nil && notice != "" {
		fmt.Fprintln(stderr, l.T("cmd.home.notice", i18n.Data{"Notice": notice, "Dir": layout.Dir}))
		if layout.LegacyDir != "" {
			fmt.Fprintln(stderr, l.T("cmd.home.legacy", i18n.Data{"Dir": layout.LegacyDir, "Env": home.EnvHome}))
		}
	}
	return layout, err
}

func bundlesDir(dataDir string) string { return filepath.Join(dataDir, "bundles") }

func addBundleCommands(root *cobra.Command, l i18n.Locale) {
	list := &cobra.Command{Use: "list", Short: l.T("cmd.list.short"), Args: cobra.NoArgs, RunE: listBundles}
	info := &cobra.Command{Use: "info", Short: l.T("cmd.info.short"), Args: cobra.NoArgs, RunE: showInfo}
	show := &cobra.Command{Use: "show " + l.T("cmd.rule_name"), Short: l.T("cmd.show.short"), Args: cobra.ExactArgs(1)}
	var options exportOptions
	export := options.command(l)
	del := &cobra.Command{Use: "delete " + l.T("cmd.rule_name"), Short: l.T("cmd.delete.short"), Args: cobra.ExactArgs(1)}
	var yes bool
	del.Flags().BoolVar(&yes, "yes", false, l.T("cmd.delete.yes"))
	for _, c := range []*cobra.Command{show, export, del} {
		c.RunE = func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !rule.ValidID(id) {
				return i18n.NewError("cmd.invalid_id", i18n.Data{"ID": id})
			}
			locale := i18n.From(cmd.Context())
			layout, err := resolveHome(cmd.ErrOrStderr(), locale)
			if err != nil {
				return err
			}
			dir := filepath.Join(bundlesDir(layout.Dir), id)
			b, err := bundle.Load(dir)
			if err != nil {
				return i18n.Wrap(err, "cmd.bundle.read", i18n.Data{"Dir": dir})
			}
			meta, err := b.Meta()
			if err != nil {
				return err
			}
			if meta.ID != id {
				return i18n.NewError("cmd.bundle.mismatch", i18n.Data{"Dir": dir, "ID": meta.ID})
			}
			if cmd == export {
				return options.exportBundle(cmd, b, id, dir)
			}
			if cmd == show {
				title := locale.T("cmd.show.title", i18n.Data{"Dir": dir})
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\n\n# spec.md\n%s\n\n# rule.yml\n%s\n# test.yml\n%s\n",
					title, b.Spec, b.RuleYAML, b.TestsYAML)
				return err
			}
			if !yes {
				if !stdinIsTerminal() {
					return i18n.NewError("cmd.delete.requires_yes")
				}
				prompt := tui.Terminal{In: cmd.InOrStdin(), Out: cmd.ErrOrStderr(), Locale: locale}
				key, err := prompt.Choose(locale.T("cmd.delete.confirm", i18n.Data{"Dir": dir}), []ask.Choice{
					{Key: "cancel", Label: locale.T("cmd.delete.cancel")},
					{Key: "delete", Label: locale.T("cmd.delete.accept")},
				})
				if errors.Is(err, ask.ErrCanceled) {
					return nil
				}
				if err != nil || key != "delete" {
					return err
				}
			}
			if err := bundle.Delete(dir); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), locale.T("cmd.delete.done", i18n.Data{"ID": id}))
			return err
		}
	}
	root.AddCommand(list, info, show, export, del)
}

func listBundles(cmd *cobra.Command, _ []string) error {
	l := i18n.From(cmd.Context())
	layout, err := resolveHome(cmd.ErrOrStderr(), l)
	if err != nil {
		return err
	}
	root := bundlesDir(layout.Dir)
	ids, err := bundle.List(root)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), l.T("cmd.list.empty"))
		return err
	}
	for _, id := range ids {
		b, err := bundle.Load(filepath.Join(root, id))
		if err != nil {
			return err
		}
		m, err := b.Meta()
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s  %s\n", id, m.Language, m.Severity, m.Message); err != nil {
			return err
		}
	}
	return nil
}

func showInfo(cmd *cobra.Command, _ []string) error {
	l := i18n.From(cmd.Context())
	layout, err := home.Resolve(os.Getenv)
	if err != nil {
		return err
	}
	ids, err := bundle.List(bundlesDir(layout.Dir))
	if err != nil {
		return err
	}
	store := draftStore(layout.Dir)
	drafts, err := store.List()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if _, err := fmt.Fprintln(out, l.T("cmd.info.install", i18n.Data{
		"Version": version, "Install": layout.InstallDir, "Data": layout.Dir, "Config": modelFiles("", layout)[1],
	})); err != nil {
		return err
	}
	if notice := layout.LocalizedNotice(l); notice != "" {
		if _, err := fmt.Fprintln(out, notice); err != nil {
			return err
		}
	}
	if layout.LegacyDir != "" {
		legacy := l.T("cmd.info.legacy", i18n.Data{"Dir": layout.LegacyDir, "Env": home.EnvHome})
		if _, err := fmt.Fprintln(out, legacy); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(out, l.T("cmd.info.paths", i18n.Data{
		"Bundles": bundlesDir(layout.Dir), "Drafts": store.Dir, "Runs": filepath.Join(layout.Dir, "runs"),
	})); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s\n%s\n", l.T("cmd.info.bundles", i18n.Data{"Count": len(ids)}),
		l.T("cmd.info.drafts", i18n.Data{"Count": len(drafts)}))
	return err
}
