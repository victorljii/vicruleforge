package main

import (
	"io"

	"github.com/spf13/cobra"
)

var version = "dev"

func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "vicruleforge",
		Short:         "把代码约定编译成经过测试的 ast-grep 规则",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(newNewCmd(stdout, stderr), newRefineCmd(), newDraftCmd(stdout, stderr))
	addBundleCommands(root)
	return root
}
