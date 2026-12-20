package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectRollbackOnSecondPublishFailure(t *testing.T) {
	for _, previous := range []string{"", "old rule"} {
		dir := t.TempDir()
		first := filepath.Join(dir, "rule.yml")
		second := filepath.Join(dir, "test.yml")
		if previous != "" {
			write(t, first, previous)
		}
		write(t, second, "old tests")
		staged := filepath.Join(dir, "prepared")
		write(t, staged, "new rule")
		files := []projectFile{
			{path: first, staged: staged, exists: previous != ""},
			{path: second, staged: filepath.Join(dir, "missing"), exists: true},
		}
		if err := publishProject(files); err == nil {
			t.Fatal("第二个暂存文件缺失时应回滚")
		}
		for path, want := range map[string]string{first: previous, second: "old tests"} {
			got, err := os.ReadFile(path)
			if want == "" && os.IsNotExist(err) {
				continue
			}
			if err != nil || string(got) != want || want == "" {
				t.Fatalf("回滚 %s：%q %v", path, got, err)
			}
		}
	}
}

func TestProjectRejectsNonRegularTarget(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "bundles", "example")
	b := example("example")
	if err := b.Save(src, false); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "example-test.yml")
	if err := os.Mkdir(bad, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ExportProject(src, root, root, true); err == nil {
		t.Fatal("不得覆盖目录")
	}
	if _, err := os.Stat(filepath.Join(root, "example.yml")); !os.IsNotExist(err) {
		t.Fatal("预检失败不应写入规则")
	}
	checkBundle(t, src, b)
}
