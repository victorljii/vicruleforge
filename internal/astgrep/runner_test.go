package astgrep

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsShim(t *testing.T) {
	tests := map[string]bool{
		`C:\npm\ast-grep.cmd`:     true,
		`C:\npm\ast-grep.CMD`:     true,
		`C:\npm\ast-grep.bat`:     true,
		`C:\bin\ast-grep.exe`:     false,
		"/usr/local/bin/ast-grep": false,
	}
	for path, want := range tests {
		if got := isShim(path); got != want {
			t.Errorf("isShim(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestFindRejectsExtensionlessPathResolvingToShim(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 使用 PATHEXT 解析 cmd 包装脚本")
	}
	path := filepath.Join(t.TempDir(), "ast-grep")
	if err := os.WriteFile(path+".cmd", []byte("@echo off\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBin, path)
	_, err := Find()
	if err == nil || !strings.Contains(err.Error(), "wrapper script") {
		t.Fatalf("err = %v", err)
	}
}
