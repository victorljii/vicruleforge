// Package evalset 读取 testdata/eval/<lang>/ 下的评测用例。
package evalset

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

type Case struct {
	Name           string
	Spec           string
	GoldenBody     string
	Bad            []string
	Good           []string
	HoldoutInvalid []string
	HoldoutValid   []string
}

// Load 把 dir 下的每个子目录读成一个用例，按名字排序。
func Load(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cases []Case
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := loadCase(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, i18n.Wrap(err, "evalset.read_case", i18n.Data{"Name": e.Name()})
		}
		cases = append(cases, c)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}

func loadCase(dir string) (Case, error) {
	c := Case{Name: filepath.Base(dir)}
	var err error
	if c.Spec, err = readText(filepath.Join(dir, "spec.md")); err != nil {
		return c, err
	}
	if c.GoldenBody, err = readText(filepath.Join(dir, "golden.yml")); err != nil {
		return c, err
	}
	groups := []struct {
		dst  *[]string
		glob string
	}{
		{&c.Bad, filepath.Join(dir, "bad*.go")},
		{&c.Good, filepath.Join(dir, "good*.go")},
		{&c.HoldoutInvalid, filepath.Join(dir, "holdout", "invalid", "*.go")},
		{&c.HoldoutValid, filepath.Join(dir, "holdout", "valid", "*.go")},
	}
	for _, g := range groups {
		if *g.dst, err = readGlob(g.glob); err != nil {
			return c, err
		}
	}
	if c.Spec == "" || len(c.Bad) == 0 {
		return c, i18n.NewError("evalset.missing_files")
	}
	return c, nil
}

func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")), nil
}

func readGlob(pattern string) ([]string, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []string
	for _, p := range paths {
		s, err := readText(p)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
