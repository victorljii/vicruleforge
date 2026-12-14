package tui

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/victorljii/vicruleforge/internal/ask"
)

const maxCandidates = 50

var skippedDirs = map[string]bool{"vendor": true, "node_modules": true}

// Candidate 是补全列表中的一条。
type Candidate struct {
	// Name 是条目名，目录以 / 结尾。
	Name string
	// Insert 是接受该候选后输入框里的路径（不含 @）。
	Insert string
	Dir    bool
}

// Complete 列出 typed 所在目录下与最后一段匹配的条目，只看一层，相对路径基于 base。
func Complete(base, typed string, mode ask.Complete, extensions ...string) []Candidate {
	quoted := strings.HasPrefix(typed, `"`)
	t := strings.ReplaceAll(strings.TrimPrefix(typed, `"`), `\`, "/")
	dirPart, prefix := "", t
	if i := strings.LastIndex(t, "/"); i >= 0 {
		dirPart, prefix = t[:i+1], t[i+1:]
	}
	listDir := filepath.FromSlash(dirPart)
	if !filepath.IsAbs(listDir) {
		listDir = filepath.Join(base, listDir)
	}
	entries, err := os.ReadDir(listDir)
	if err != nil {
		return nil
	}
	lower := strings.ToLower(prefix)
	var out []Candidate
	for _, e := range entries {
		name := e.Name()
		isDir := e.IsDir()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if isDir && skippedDirs[name] {
			continue
		}
		if !isDir && (mode != ask.CompleteFiles || !slices.Contains(extensions, strings.ToLower(filepath.Ext(name)))) {
			continue
		}
		if !strings.Contains(strings.ToLower(name), lower) {
			continue
		}
		path := dirPart + name
		display := name
		if isDir {
			path += "/"
			display += "/"
		}
		if quoted || strings.ContainsAny(path, " #") {
			path = `"` + path
			if !isDir {
				path += `"`
			}
		}
		out = append(out, Candidate{Name: display, Insert: path, Dir: isDir})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ap := strings.HasPrefix(strings.ToLower(a.Name), lower)
		bp := strings.HasPrefix(strings.ToLower(b.Name), lower)
		if ap != bp {
			return ap
		}
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if len(out) > maxCandidates {
		out = out[:maxCandidates]
	}
	return out
}
