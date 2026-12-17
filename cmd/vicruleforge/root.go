package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

var version = "dev"

func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	return localizedRoot(stdout, stderr, i18n.Locale{})
}

func localizedRoot(stdout, stderr io.Writer, l i18n.Locale) *cobra.Command {
	root := &cobra.Command{
		Use:           "vicruleforge",
		Short:         l.T("cli.short"),
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.PersistentFlags().String("locale", "", l.T("cli.locale", i18n.Data{"Tags": strings.Join(i18n.Supported(), ", ")}))
	root.AddCommand(newNewCmd(stdout, stderr, l), newRefineCmd(l), newDraftCmd(stdout, stderr, l))
	addBundleCommands(root, l)
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	localizeBuiltins(root, l)
	root.SetFlagErrorFunc(flagError)
	root.SetUsageFunc(func(cmd *cobra.Command) error {
		return printUsage(cmd, l)
	})
	return root
}

func localizeBuiltins(cmd *cobra.Command, l i18n.Locale) {
	if validate := cmd.Args; validate != nil {
		cmd.Args = func(c *cobra.Command, args []string) error {
			if err := validate(c, args); err != nil {
				return i18n.NewError("cli.arguments", i18n.Data{"Usage": usageLine(c, l)})
			}
			return nil
		}
	}
	cmd.InitDefaultHelpFlag()
	cmd.Flags().Lookup("help").Usage = l.T("cli.help", i18n.Data{"Name": cmd.CommandPath()})
	if cmd.Version != "" {
		cmd.InitDefaultVersionFlag()
		cmd.Flags().Lookup("version").Usage = l.T("cli.version", i18n.Data{"Name": cmd.Name()})
	}
	switch cmd.Name() {
	case "help":
		cmd.Use = "help [" + l.T("cli.command") + "]"
		cmd.Short, cmd.Long = l.T("cli.help_command"), ""
		run := cmd.Run
		cmd.Run = func(c *cobra.Command, args []string) {
			if _, _, err := c.Root().Find(args); err != nil {
				c.Println(l.T("cli.unknown_help", i18n.Data{"Topic": strings.Join(args, " ")}))
				_ = c.Root().Usage()
				return
			}
			run(c, args)
		}
	case "completion":
		cmd.Short, cmd.Long = l.T("cli.completion"), ""
	}
	if cmd.HasParent() && cmd.Parent().Name() == "completion" {
		cmd.Short = l.T("cli.completion_shell", i18n.Data{"Shell": cmd.Name()})
		cmd.Long = cmd.Short + "\n\n" + l.T("cli.completion."+cmd.Name(), i18n.Data{"Path": cmd.CommandPath()})
		if f := cmd.Flags().Lookup("no-descriptions"); f != nil {
			f.Usage = l.T("cli.no_descriptions")
		}
	}
	for _, child := range cmd.Commands() {
		localizeBuiltins(child, l)
	}
}

func flagError(_ *cobra.Command, err error) error {
	switch e := err.(type) {
	case *pflag.NotExistError:
		name := "--" + e.GetSpecifiedName()
		if e.GetSpecifiedShortnames() != "" {
			name = "-" + e.GetSpecifiedName()
		}
		return i18n.Wrap(err, "cli.unknown_flag", i18n.Data{"Flag": name})
	case *pflag.ValueRequiredError:
		return i18n.Wrap(err, "cli.flag_required", i18n.Data{"Flag": "--" + e.GetFlag().Name})
	case *pflag.InvalidValueError:
		return i18n.Wrap(err, "cli.invalid_flag_value", i18n.Data{"Flag": "--" + e.GetFlag().Name, "Value": e.GetValue()})
	case *pflag.InvalidSyntaxError:
		return i18n.Wrap(err, "cli.invalid_flag", i18n.Data{"Flag": e.GetSpecifiedFlag()})
	}
	return err
}

func usageLine(cmd *cobra.Command, l i18n.Locale) string {
	return strings.Replace(cmd.UseLine(), "[flags]", "["+l.T("cli.options")+"]", 1)
}

func printUsage(cmd *cobra.Command, l i18n.Locale) error {
	out := cmd.OutOrStderr()
	fmt.Fprintln(out, l.T("cli.usage"))
	if cmd.Runnable() {
		fmt.Fprintln(out, "  "+usageLine(cmd, l))
	}
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(out, "  %s [%s]\n\n%s\n", cmd.CommandPath(), l.T("cli.command"), l.T("cli.commands"))
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() || sub.Name() == "help" {
				fmt.Fprintf(out, "  %-*s %s\n", sub.NamePadding(), sub.Name(), sub.Short)
			}
		}
	}
	printFlags := func(title string, flags *pflag.FlagSet) {
		if flags.HasAvailableFlags() {
			fmt.Fprintln(out, "\n"+l.T(title))
			fmt.Fprint(out, strings.ReplaceAll(flags.FlagUsages(), "(default ", "("+l.T("cli.default")+" "))
		}
	}
	printFlags("cli.flags", cmd.LocalFlags())
	printFlags("cli.global_flags", cmd.InheritedFlags())
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintln(out, "\n"+l.T("cli.more", i18n.Data{"Path": cmd.CommandPath()}))
	}
	return nil
}
