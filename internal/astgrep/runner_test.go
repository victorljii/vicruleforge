package astgrep

import "testing"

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
