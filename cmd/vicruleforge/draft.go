package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/tui"
)

func draftStore(dataDir string) draft.Store {
	return draft.Store{Dir: filepath.Join(dataDir, "drafts")}
}

func newDraftCmd(stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{Use: "draft", Short: "管理本地规则草稿"}
	var store draft.Store
	cmd.PersistentPreRunE = func(*cobra.Command, []string) error {
		layout, err := resolveHome(stderr)
		if err != nil {
			return err
		}
		store = draftStore(layout.Dir)
		return nil
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "按最近更新时间列出草稿",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return listDrafts(store, stdout)
		},
	})
	var yes bool
	del := &cobra.Command{
		Use:   "delete <规则名>",
		Short: "删除指定的本地草稿，不影响已导出的规则",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := tui.Terminal{In: cmd.InOrStdin(), Out: stderr}
			return deleteDraft(store, args[0], yes, prompt, stdout)
		},
	}
	del.Flags().BoolVar(&yes, "yes", false, "跳过删除确认（非交互运行时必填）")
	cmd.AddCommand(del)
	return cmd
}

func deleteDraft(store draft.Store, id string, yes bool, prompt ask.Prompter, out io.Writer) error {
	if !rule.ValidID(id) {
		return fmt.Errorf("无效的规则名 %q", id)
	}
	if !yes {
		if !store.Exists(id) {
			return fmt.Errorf("%s：%w", id, draft.ErrNotFound)
		}
		if !stdinIsTerminal() {
			return errors.New("非交互删除草稿需要明确指定 --yes")
		}
		key, err := prompt.Choose("确认删除草稿 "+id+"？", []ask.Choice{
			{Key: "cancel", Label: "取消（保留草稿）"},
			{Key: "delete", Label: "确认删除"},
		})
		if errors.Is(err, ask.ErrCanceled) {
			return nil
		}
		if err != nil || key != "delete" {
			return err
		}
	}
	if err := store.Delete(id); err != nil {
		return fmt.Errorf("%s：%w", id, err)
	}
	_, err := fmt.Fprintf(out, "已删除草稿 %s\n", id)
	return err
}

func listDrafts(store draft.Store, out io.Writer) error {
	entries, err := store.List()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		_, err := fmt.Fprintln(out, "暂无草稿")
		return err
	}
	// 规则名只含 ASCII，中文表头每字占两列。
	width := 6
	for _, e := range entries {
		width = max(width, len(e.ID))
	}
	if _, err := fmt.Fprintf(out, "%-*s  语言    违规  合规  更新时间          继续命令\n", width-3, "规则名"); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Corrupt {
			_, err = fmt.Fprintf(out, "%-*s  已损坏\n", width, e.ID)
		} else {
			if e.Language == "" {
				e.Language = lang.DefaultID
			}
			action := "new"
			if e.Refining {
				action = "refine"
			}
			_, err = fmt.Fprintf(out, "%-*s  %-6s  %4d  %4d  %s  %s\n", width, e.ID, e.Language,
				e.Invalid, e.Valid, e.UpdatedAt.Format("2006-01-02 15:04"), action)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
