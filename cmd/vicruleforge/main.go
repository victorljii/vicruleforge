package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const (
	exitOK              = 0
	exitError           = 1
	exitUnexpressible   = 2
	exitRepairExhausted = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root := newRootCmd(stdout, stderr)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(stderr, "错误：", err)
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
	default:
		return exitError
	}
}
