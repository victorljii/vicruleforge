package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Cobra renders help before running hooks. ParseAll visits flag values without
// assigning them, so array flags such as --bad are not populated twice.
func localeFlag(root *cobra.Command, args []string) (string, error) {
	cmd, rest, findErr := root.Find(args)
	flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.ParseErrorsAllowlist.UnknownFlags = true // Only the locale pass skips unknown flags.
	flags.AddFlagSet(cmd.LocalFlags())
	flags.AddFlagSet(cmd.InheritedFlags())
	var locale string
	// Leave reporting of malformed flags to the real Cobra invocation.
	_ = flags.ParseAll(rest, func(f *pflag.Flag, value string) error {
		if f.Name == "locale" {
			locale = strings.TrimSpace(value)
		}
		return nil
	})
	if findErr != nil && flags.NArg() > 0 {
		name := flags.Arg(0)
		return locale, i18n.Wrap(findErr, "cli.unknown_command", i18n.Data{
			"Name": name, "Suggestions": strings.Join(root.SuggestionsFor(name), ", "),
		})
	}
	return locale, findErr
}

// Read only the locale field. Local commands and help must not require a
// working model configuration; model-using commands still validate it later.
func preferredLocale() string {
	if value := strings.TrimSpace(os.Getenv("VICRULEFORGE_LOCALE")); value != "" {
		return value
	}
	cwd, _ := os.Getwd()
	layout, err := home.Resolve(os.Getenv)
	files := []string{configFileName}
	if err == nil {
		files = modelFiles(cwd, layout)
	}
	for _, name := range files {
		var config struct {
			Locale string `yaml:"locale"`
		}
		data, err := os.ReadFile(name)
		if err == nil && yaml.Unmarshal(data, &config) == nil {
			if value := strings.TrimSpace(config.Locale); value != "" {
				return value
			}
		}
	}
	return ""
}

func commandLocale(root *cobra.Command, args []string, stderr io.Writer) (i18n.Locale, error) {
	value, err := localeFlag(root, args)
	if value == "" {
		value = preferredLocale()
	}
	l, ok := i18n.Match(value)
	if !ok {
		fmt.Fprintln(stderr, l.T("cli.unsupported", i18n.Data{
			"Requested": value, "Tags": strings.Join(i18n.Supported(), ", "),
		}))
	}
	return l, err
}
