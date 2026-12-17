package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

const (
	exitOK              = 0
	exitError           = 1
	exitUnexpressible   = 2
	exitRepairExhausted = 3
	exitAborted         = 4
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root := newRootCmd(stdout, stderr)
	l, findErr := commandLocale(root, args, stderr)
	if l.Tag() != (i18n.Locale{}).Tag() {
		root = localizedRoot(stdout, stderr, l)
	}
	root.SetArgs(args)
	if err := root.ExecuteContext(i18n.With(ctx, l)); err != nil {
		// Cobra also registers hidden completion commands at execution time.
		if findErr != nil {
			err = findErr
		}
		if !errors.Is(err, wizard.ErrAborted) {
			fmt.Fprintln(stderr, l.T("cli.error", i18n.Data{"Err": l.Error(err)}))
		}
		return exitCode(err)
	}
	return exitOK
}

func exitCode(err error) int {
	var ue *stages.UnexpressibleError
	var re *pipeline.RepairExhaustedError
	switch {
	case errors.As(err, &ue):
		return exitUnexpressible
	case errors.As(err, &re):
		return exitRepairExhausted
	case errors.Is(err, wizard.ErrAborted):
		return exitAborted
	default:
		return exitError
	}
}
