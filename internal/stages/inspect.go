package stages

import (
	"context"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Inspect 为每个用户用例导出语法树。
func Inspect(ctx context.Context, d *Deps, s *Session) error {
	for _, c := range s.Cases {
		if c.Origin != OriginUser {
			continue
		}
		if err := ensureAST(ctx, d, c); err != nil {
			return err
		}
	}
	return nil
}

func ensureAST(ctx context.Context, d *Deps, c *Case) error {
	if c.AST != "" {
		return nil
	}
	tree, err := d.AstGrep.DumpAST(ctx, d.Lang.ID(), c.Code)
	if err != nil {
		return i18n.Wrap(err, "stages.dump_ast", i18n.Data{"Name": c.Name})
	}
	c.AST = tree
	return nil
}
