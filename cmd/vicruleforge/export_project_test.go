package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

func projectFixture(t *testing.T) string {
	t.Helper()
	store := tempDrafts(t)
	t.Chdir(t.TempDir())
	return makeExample(t, bundlesDir(filepath.Dir(store.Dir)))
}

func checkProjectFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s：%v，内容 %q，期望 %q", path, err, data, want)
	}
}

func TestExportProjectOffline(t *testing.T) {
	src := projectFixture(t)
	testDir := filepath.Join(t.TempDir(), "test cases")
	var out, stderr bytes.Buffer
	args := []string{"export", "example", "--rule-dir", "rules", "--test-dir", testDir, "--locale", "zh-CN"}
	if code := run(args, &out, &stderr); code != 0 || out.Len() > 0 {
		t.Fatalf("离线项目导出失败：%d %s %s", code, &out, &stderr)
	}
	for dir, name := range map[string]string{"rules": "rule.yml", testDir: "test.yml"} {
		file := "example.yml"
		if name == "test.yml" {
			file = "example-test.yml"
		}
		want, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		checkProjectFile(t, filepath.Join(dir, file), string(want))
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || !strings.Contains(stderr.String(), file) {
			t.Fatalf("每个目标目录只应有一个 YAML 文件：%v %v %s", entries, err, &stderr)
		}
	}
	if _, err := os.Stat("sgconfig.yml"); !os.IsNotExist(err) {
		t.Fatal("不应生成项目配置")
	}
}

func TestExportProjectOptions(t *testing.T) {
	src := projectFixture(t)
	for _, flags := range [][]string{
		{"--rule-dir", "rules"}, {"--test-dir", "tests"},
		{"--rule-dir", "rules", "--test-dir="},
		{"--rule-dir", "rules", "--test-dir", "tests", "-o", "copy"},
		{"-o", "copy", "--rule-dir="},
		{"--rule-dir", src, "--test-dir", "tests"},
	} {
		var out, stderr bytes.Buffer
		if code := run(append([]string{"export", "example"}, flags...), &out, &stderr); code != exitError {
			t.Errorf("应拒绝 %v：%d %s", flags, code, &stderr)
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("错误参数不应创建输出：%v %v", entries, err)
	}
}

func TestExportProjectConflict(t *testing.T) {
	src := projectFixture(t)
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = old })
	if err := os.Mkdir("tests", 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join("tests", "example-test.yml")
	if err := os.WriteFile(target, []byte("id: other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"export", "example", "--rule-dir", "rules", "--test-dir", "tests"}
	var out, stderr bytes.Buffer
	if code := run(args, &out, &stderr); code != exitError || !strings.Contains(stderr.String(), "--overwrite") {
		t.Fatalf("仅测试文件冲突时也要拒绝写入：%d %s", code, &stderr)
	}
	if _, err := os.Stat("rules/example.yml"); !os.IsNotExist(err) {
		t.Fatal("不应只写入规则文件")
	}
	checkProjectFile(t, target, "id: other\n")
	if code := run(append(args, "--overwrite"), &out, &stderr); code != 0 {
		t.Fatalf("不应校验目标文件 ID：%d %s", code, &stderr)
	}
	data, err := os.ReadFile(filepath.Join(src, "test.yml"))
	if err != nil {
		t.Fatal(err)
	}
	checkProjectFile(t, target, string(data))
}

func TestExportProjectConfirmation(t *testing.T) {
	src := projectFixture(t)
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return true }
	t.Cleanup(func() { stdinIsTerminal = old })
	files := map[string]string{"rules/example.yml": "rule.yml", "tests/example-test.yml": "test.yml"}
	for dst := range files {
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte("not: [yaml"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"\r", "\x03", "2"} {
		var out, stderr bytes.Buffer
		cmd := newRootCmd(&out, &stderr)
		cmd.SetIn(strings.NewReader(key))
		cmd.SetArgs([]string{"export", "example", "--rule-dir", "rules", "--test-dir", "tests"})
		l, _ := i18n.Match("zh-CN")
		if err := cmd.ExecuteContext(i18n.With(t.Context(), l)); err != nil {
			t.Fatalf("按键 %q：%v", key, err)
		}
		for dst, from := range files {
			if !strings.Contains(stderr.String(), filepath.Base(dst)) {
				t.Fatalf("确认提示缺少 %s：%s", dst, &stderr)
			}
			want := "not: [yaml"
			if key == "2" {
				data, err := os.ReadFile(filepath.Join(src, from))
				if err != nil {
					t.Fatal(err)
				}
				want = string(data)
			}
			checkProjectFile(t, dst, want)
		}
	}
}

func TestExportProjectAstGrep(t *testing.T) {
	ag := astgreptest.Runner(t)
	projectFixture(t)
	const config = "ruleDirs:\n  - rules\ntestConfigs:\n  - testDir: rule-tests\n"
	if err := os.WriteFile("sgconfig.yml", []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"export", "example", "--rule-dir", "rules", "--test-dir", "rule-tests"}
	if code := run(args, &out, &stderr); code != exitOK {
		t.Fatal(stderr.String())
	}
	checkProjectFile(t, "sgconfig.yml", config)
	result, err := exec.CommandContext(t.Context(), ag.Bin, "test", "--skip-snapshot-tests", "--color", "never").CombinedOutput()
	if err != nil || !bytes.Contains(result, []byte("example")) {
		t.Fatalf("ast-grep 未成功运行导出的测试：%v\n%s", err, result)
	}
	t.Logf("%s", result)
}
