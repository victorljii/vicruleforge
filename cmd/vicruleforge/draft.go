package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/tui"
)

func draftStore(dataDir string) draft.Store {
	return draft.Store{Dir: filepath.Join(dataDir, "drafts")}
}

func newDraftCmd(stdout, stderr io.Writer, l i18n.Locale) *cobra.Command {
	cmd := &cobra.Command{Use: "draft", Short: l.T("cmd.draft.short")}
	var store draft.Store
	cmd.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		layout, err := resolveHome(stderr, i18n.From(cmd.Context()))
		if err != nil {
			return err
		}
		store = draftStore(layout.Dir)
		return nil
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: l.T("cmd.draft.list.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return listDrafts(store, stdout, i18n.From(cmd.Context()))
		},
	})
	var yes bool
	del := &cobra.Command{
		Use:   "delete " + l.T("cmd.rule_name"),
		Short: l.T("cmd.draft.delete.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			locale := i18n.From(cmd.Context())
			prompt := tui.Terminal{In: cmd.InOrStdin(), Out: stderr, Locale: locale}
			return deleteDraft(store, args[0], yes, prompt, stdout, locale)
		},
	}
	del.Flags().BoolVar(&yes, "yes", false, l.T("cmd.delete.yes"))
	cmd.AddCommand(del)
	return cmd
}

func deleteDraft(store draft.Store, id string, yes bool, prompt ask.Prompter, out io.Writer, l i18n.Locale) error {
	if !rule.ValidID(id) {
		return i18n.NewError("cmd.invalid_id", i18n.Data{"ID": id})
	}
	if !yes {
		if !store.Exists(id) {
			return i18n.Wrap(draft.ErrNotFound, "cmd.draft.error", i18n.Data{"ID": id})
		}
		if !stdinIsTerminal() {
			return i18n.NewError("cmd.draft.delete.requires_yes")
		}
		key, err := prompt.Choose(l.T("cmd.draft.delete.confirm", i18n.Data{"ID": id}), []ask.Choice{
			{Key: "cancel", Label: l.T("cmd.draft.delete.cancel")},
			{Key: "delete", Label: l.T("cmd.delete.accept")},
		})
		if errors.Is(err, ask.ErrCanceled) {
			return nil
		}
		if err != nil || key != "delete" {
			return err
		}
	}
	if err := store.Delete(id); err != nil {
		return i18n.Wrap(err, "cmd.draft.error", i18n.Data{"ID": id})
	}
	_, err := fmt.Fprintln(out, l.T("cmd.draft.delete.done", i18n.Data{"ID": id}))
	return err
}

func listDrafts(store draft.Store, out io.Writer, l i18n.Locale) error {
	entries, err := store.List()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		_, err := fmt.Fprintln(out, l.T("cmd.draft.list.empty"))
		return err
	}
	// 按终端显示宽度对齐本地化表头，规则名和语言标识均为 ASCII。
	headers := []string{
		l.T("cmd.draft.column.rule"), l.T("cmd.draft.column.language"), l.T("cmd.draft.column.invalid"),
		l.T("cmd.draft.column.valid"), l.T("cmd.draft.column.updated"), l.T("cmd.draft.column.resume"),
	}
	const timeFormat = "2006-01-02 15:04"
	widths := []int{0, 0, 4, 4, len(timeFormat)}
	for _, e := range entries {
		widths[0] = max(widths[0], len(e.ID))
		widths[1] = max(widths[1], len(e.Language), len(lang.DefaultID))
	}
	for i, width := range widths {
		size := lipgloss.Width(headers[i])
		widths[i] = max(width, size)
		headers[i] += strings.Repeat(" ", widths[i]-size)
	}
	if _, err := fmt.Fprintln(out, strings.Join(headers, "  ")); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Corrupt {
			_, err = fmt.Fprintf(out, "%-*s  %s\n", widths[0], e.ID, l.T("cmd.draft.corrupt"))
		} else {
			if e.Language == "" {
				e.Language = lang.DefaultID
			}
			action := "new"
			if e.Refining {
				action = "refine"
			} else if e.External {
				action = l.T("cmd.draft.external")
			}
			_, err = fmt.Fprintf(out, "%-*s  %-*s  %*d  %*d  %-*s  %s\n", widths[0], e.ID, widths[1], e.Language,
				widths[2], e.Invalid, widths[3], e.Valid, widths[4], e.UpdatedAt.Format(timeFormat), action)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
