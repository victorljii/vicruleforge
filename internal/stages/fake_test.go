package stages_test

import (
	"context"

	"github.com/victorljii/vicruleforge/internal/astgrep"
)

type fakeAstGrep struct {
	tree    string
	matches []astgrep.Match
	err     error
	dumped  []string
	scans   int
}

func (f *fakeAstGrep) DumpAST(_ context.Context, _, code string) (string, error) {
	f.dumped = append(f.dumped, code)
	return f.tree, nil
}

func (f *fakeAstGrep) ScanRule(context.Context, string, ...string) ([]astgrep.Match, error) {
	f.scans++
	return f.matches, f.err
}
