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
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/tui"
)

func resolveHome(stderr io.Writer) (home.Layout, error) {
	layout, err := home.Resolve(os.Getenv)
	if err == nil && layout.Notice != "" {
		fmt.Fprintf(stderr, "%s 当前数据目录：%s\n", layout.Notice, layout.Dir)
		if layout.LegacyDir != "" {
			fmt.Fprintf(stderr, "旧草稿和运行记录仍在 %s，可设置 %s 指向此处继续使用。\n", layout.LegacyDir, home.EnvHome)
		}
	}
	return layout, err
}

func bundlesDir(dataDir string) string { return filepath.Join(dataDir, "bundles") }

func addBundleCommands(root *cobra.Command) {
	list := &cobra.Command{Use: "list", Short: "列出正式规则包", Args: cobra.NoArgs, RunE: listBundles}
	info := &cobra.Command{Use: "info", Short: "查看工具、数据目录和规则包数量", Args: cobra.NoArgs, RunE: showInfo}
	show := &cobra.Command{Use: "show <规则名>", Short: "查看规则包的规范、规则和用例", Args: cobra.ExactArgs(1)}
	del := &cobra.Command{Use: "delete <规则名>", Short: "删除主规则包，保留草稿、运行记录和其他副本", Args: cobra.ExactArgs(1)}
	var yes bool
	del.Flags().BoolVar(&yes, "yes", false, "跳过删除确认（非交互运行时必填）")
	for _, c := range []*cobra.Command{show, del} {
		c.RunE = func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !rule.ValidID(id) {
				return fmt.Errorf("无效的规则名 %q", id)
			}
			layout, err := resolveHome(cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			dir := filepath.Join(bundlesDir(layout.Dir), id)
			b, err := bundle.Load(dir)
			if err != nil {
				return fmt.Errorf("读取规则包 %s 失败：%w", dir, err)
			}
			meta, err := b.Meta()
			if err != nil {
				return err
			}
			if meta.ID != id {
				return fmt.Errorf("规则包目录 %s 与规则名 %s 不一致", dir, meta.ID)
			}
			if cmd == show {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "规则包：%s\n\n# spec.md\n%s\n\n# rule.yml\n%s\n# test.yml\n%s\n",
					dir, b.Spec, b.RuleYAML, b.TestsYAML)
				return err
			}
			if !yes {
				if !stdinIsTerminal() {
					return errors.New("非交互删除规则包需要明确指定 --yes")
				}
				prompt := tui.Terminal{In: cmd.InOrStdin(), Out: cmd.ErrOrStderr()}
				key, err := prompt.Choose("确认删除规则包 "+dir+"？", []ask.Choice{
					{Key: "cancel", Label: "取消（保留规则包）"},
					{Key: "delete", Label: "确认删除"},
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
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "已删除规则包 %s\n", id)
			return err
		}
	}
	root.AddCommand(list, info, show, del)
}

func listBundles(cmd *cobra.Command, _ []string) error {
	layout, err := resolveHome(cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	root := bundlesDir(layout.Dir)
	ids, err := bundle.List(root)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "暂无规则包")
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
	l, err := home.Resolve(os.Getenv)
	if err != nil {
		return err
	}
	ids, err := bundle.List(bundlesDir(l.Dir))
	if err != nil {
		return err
	}
	store := draftStore(l.Dir)
	drafts, err := store.List()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "VicRuleForge %s\n程序目录：%s\n数据目录：%s\n全局配置：%s\n", version, l.InstallDir, l.Dir, modelFiles("", l)[1])
	if l.Notice != "" {
		fmt.Fprintln(out, l.Notice)
	}
	if l.LegacyDir != "" {
		fmt.Fprintf(out, "旧数据目录：%s（可设置 %s 指向此处继续使用）\n", l.LegacyDir, home.EnvHome)
	}
	fmt.Fprintf(out, "规则目录：%s\n草稿目录：%s\n运行记录：%s\n", bundlesDir(l.Dir), store.Dir, filepath.Join(l.Dir, "runs"))
	_, err = fmt.Fprintf(out, "已有规则：%d 条\n未完成草稿：%d 条\n", len(ids), len(drafts))
	return err
}
