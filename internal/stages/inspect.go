package stages

import (
	"context"
	"fmt"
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
		return fmt.Errorf("导出用例 %s 的语法树失败：%w", c.Name, err)
	}
	c.AST = tree
	return nil
}
