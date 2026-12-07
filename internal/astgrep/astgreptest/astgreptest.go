// Package astgreptest 为测试提供真实的 ast-grep。
package astgreptest

import (
	"context"
	"os"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
)

const EnvRequire = "VICRULEFORGE_REQUIRE_ASTGREP"

// Runner 返回可用的 ast-grep；找不到或版本过低时跳过测试，设置了 EnvRequire 时改为失败。
func Runner(t testing.TB) *astgrep.Runner {
	t.Helper()
	r, err := astgrep.Find()
	if err == nil {
		_, err = r.CheckVersion(context.Background())
	}
	if err != nil {
		if os.Getenv(EnvRequire) != "" {
			t.Fatalf("需要 ast-grep：%v", err)
		}
		t.Skipf("跳过：%v", err)
	}
	return r
}
