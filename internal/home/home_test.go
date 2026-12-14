package home_test

import (
	"path/filepath"
	"testing"

	"github.com/victorljii/vicruleforge/internal/home"
)

func TestDirPrefersEnv(t *testing.T) {
	want := t.TempDir()
	got, err := home.Dir(func(k string) string {
		if k == home.EnvHome {
			return want
		}
		return ""
	})
	if err != nil || got != want {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestDirDefaultsToUserConfigDir(t *testing.T) {
	got, err := home.Dir(func(string) string { return "" })
	if err != nil {
		t.Skipf("当前环境没有用户配置目录：%v", err)
	}
	if filepath.Base(got) != "vicruleforge" {
		t.Fatalf("got %q", got)
	}
}
