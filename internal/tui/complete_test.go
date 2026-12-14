package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/victorljii/vicruleforge/internal/ask"
)

func mkTree(t *testing.T, paths ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		if p[len(p)-1] == '/' {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("package p\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func names(cs []Candidate) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Insert)
	}
	return out
}

func TestCompleteGoFiles(t *testing.T) {
	root := mkTree(t, "internal/x.go", "cmd/", "a.go", "b.txt", ".git/", "vendor/", "node_modules/", "my dir/c.go", "main_in.go")
	tests := []struct {
		typed string
		want  []string
	}{
		{"", []string{"cmd/", "internal/", `"my dir/`, "a.go", "main_in.go"}},
		{"in", []string{"internal/", "main_in.go"}},
		{"IN", []string{"internal/", "main_in.go"}},
		{"internal/", []string{"internal/x.go"}},
		{`internal\`, []string{"internal/x.go"}},
		{`"my dir/`, []string{`"my dir/c.go"`}},
		{"my", []string{`"my dir/`}},
		{".gi", []string{".git/"}},
		{"missing/", nil},
	}
	for _, tt := range tests {
		got := names(Complete(root, tt.typed, ask.CompleteFiles, ".go"))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Complete(%q) = %q, want %q", tt.typed, got, tt.want)
		}
	}
}

func TestCompleteSourceExtensions(t *testing.T) {
	root := mkTree(t, "src/", "Demo.java", "Demo.kt", "Script.kts", "demo.go")
	for _, tt := range []struct {
		exts []string
		want []string
	}{
		{[]string{".java"}, []string{"src/", "Demo.java"}},
		{[]string{".kt", ".kts"}, []string{"src/", "Demo.kt", "Script.kts"}},
	} {
		got := names(Complete(root, "", ask.CompleteFiles, tt.exts...))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: got %q, want %q", tt.exts, got, tt.want)
		}
	}
}

func TestCompleteDirsOnly(t *testing.T) {
	root := mkTree(t, "rules/", "rule-tests/", "a.go")
	got := names(Complete(root, "ru", ask.CompleteDirs))
	want := []string{"rule-tests/", "rules/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCompleteAbsolutePath(t *testing.T) {
	root := mkTree(t, "sub/a.go")
	typed := filepath.ToSlash(root) + "/sub/"
	got := Complete(t.TempDir(), typed, ask.CompleteFiles, ".go")
	if len(got) != 1 || got[0].Insert != typed+"a.go" {
		t.Fatalf("got %+v", got)
	}
}
