package bundle

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

func example(id string) Bundle {
	return Bundle{
		RuleYAML: "id: " + id + `
language: go
severity: warning
message: 不要使用 defer
rule:
  kind: defer_statement
`,
		TestsYAML: "id: " + id + `
valid:
  - "package p\nfunc f() { g() }"
invalid:
  - "package p\nfunc f() { defer g() }"
`,
		Spec: "## Specification\r\n\r\n  # 不要使用 defer\r\n\r\n保留空白  ",
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkBundle(t *testing.T, dir string, want Bundle) {
	t.Helper()
	got, err := Load(dir)
	if err != nil || got != want {
		t.Fatalf("读取 %s：%+v，错误：%v", dir, got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("规则包应仅有三个文件：%v，错误：%v", entries, err)
	}
}

func TestRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out", "不同于规则名")
	b := example("no-defer")
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	checkBundle(t, dir, b)
	meta, err := b.Meta()
	if err != nil || meta != (rule.Meta{ID: "no-defer", Language: "go", Severity: "warning", Message: "不要使用 defer"}) {
		t.Fatalf("元信息：%+v，错误：%v", meta, err)
	}
	tests, err := b.Tests()
	if err != nil || tests.ID != meta.ID ||
		!slices.Equal(tests.Valid, []string{"package p\nfunc f() { g() }"}) ||
		!slices.Equal(tests.Invalid, []string{"package p\nfunc f() { defer g() }"}) {
		t.Fatalf("用例：%+v，错误：%v", tests, err)
	}
	b.Spec = "## Specification\n\n修改后的规范\n"
	if err := b.Save(dir, true); err != nil {
		t.Fatal(err)
	}
	checkBundle(t, dir, b)
	if err := Delete(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("未删除规则包目录：%v", err)
	}
}

func TestInvalidBundle(t *testing.T) {
	b := example("no-defer")
	for _, tc := range []struct{ name, file, text string }{
		{"缺文件", "test.yml", ""},
		{"规范为空", "spec.md", " \r\n"},
		{"旧格式", "spec.md", "旧规范"},
		{"缺少规范", "spec.md", "## Purpose\n\nwhy"},
		{"空规范正文", "spec.md", "## Specification\n \n## Additional specification\n- extra"},
		{"空目的", "spec.md", "## Purpose\n\n## Specification\nx"},
		{"顺序错误", "spec.md", "## Specification\nx\n## Purpose\nwhy"},
		{"重复规范", "spec.md", "## Specification\nx\n## Specification\ny"},
		{"未知标题", "spec.md", "## Specification\nx\n## Notes\ny"},
		{"多余前缀", "spec.md", "\n## Specification\nx"},
		{"标题不精确", "spec.md", "## Specification \nx"},
		{"缺少列表", "spec.md", "## Specification\nx\n## Additional specification\ntext"},
		{"空条目", "spec.md", "## Specification\nx\n## Additional specification\n-  \n- y"},
		{"未缩进", "spec.md", "## Specification\nx\n## Additional specification\n- y\nz"},
		{"条目嵌入标题", "spec.md", "## Specification\nx\n## Additional specification\n- y\n  ## Notes"},
		{"重复补充", "spec.md", "## Specification\nx\n## Additional specification\n- y\n## Additional specification\n- z"},
		{"元信息无效", "rule.yml", strings.Replace(b.RuleYAML, "warning", "fatal", 1)},
		{"缺规则主体", "rule.yml", strings.Split(b.RuleYAML, "rule:")[0]},
		{"规则损坏", "rule.yml", "rule: ["},
		{"用例损坏", "test.yml", "id: no-defer\ninvalid: ["},
		{"ID 不一致", "test.yml", example("other").TestsYAML},
		{"多份文档", "test.yml", b.TestsYAML + "---\nid: other\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "rule.yml"), b.RuleYAML)
			write(t, filepath.Join(dir, "spec.md"), b.Spec)
			if tc.text != "" {
				write(t, filepath.Join(dir, "test.yml"), b.TestsYAML)
				write(t, filepath.Join(dir, tc.file), tc.text)
			}
			if _, err := Load(dir); err == nil {
				t.Fatal("不应读入无效规则包")
			}
			if b.Save(dir, true) == nil || Delete(dir) == nil {
				t.Fatal("不应覆盖或删除无效规则包")
			}
			got, err := os.ReadFile(filepath.Join(dir, tc.file))
			if tc.text == "" && !os.IsNotExist(err) || tc.text != "" && (err != nil || string(got) != tc.text) {
				t.Fatalf("原文件发生变化：%q，错误：%v", got, err)
			}
		})
	}
}

func TestBundleDiagnostics(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	_, err := (Bundle{RuleYAML: "id: demo\nseverity: error\nmessage: m\n"}).Meta()
	var problems rule.Problems
	if !errors.As(err, &problems) || err.Error() != "rule.yml: missing language" || zh.Error(err) != "rule.yml：缺少 language" {
		t.Fatalf("metadata error = %v", err)
	}
	_, err = (Bundle{TestsYAML: "id: demo\n---\nid: another\n"}).Tests()
	if err == nil || err.Error() != "cannot parse test.yml: only one YAML document is allowed" || zh.Error(err) != "解析 test.yml：只允许一份 YAML 文档" {
		t.Fatalf("test file error = %v", err)
	}
}

func TestConflictPreservesFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "no-defer")
	b := example("no-defer")
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	next := b
	next.Spec = "## Specification\n\n新规范"
	if !errors.Is(next.Save(dir, false), os.ErrExist) || example("other").Save(dir, true) == nil {
		t.Fatal("新建重名或覆盖不同 ID 时必须失败")
	}
	checkBundle(t, dir, b)
	bad := next
	bad.TestsYAML = example("other").TestsYAML
	if bad.Save(dir, true) == nil {
		t.Fatal("不能写入无效规则包")
	}
	checkBundle(t, dir, b)
	extra := filepath.Join(dir, "notes.md")
	write(t, extra, "保留")
	if next.Save(dir, true) == nil || Delete(dir) == nil {
		t.Fatal("不能修改含额外文件的目录")
	}
	if got, err := os.ReadFile(extra); err != nil || string(got) != "保留" {
		t.Fatalf("额外文件被改动：%q，错误：%v", got, err)
	}
	if got, err := Load(dir); err != nil || got != b {
		t.Fatalf("原包被改动：%+v，错误：%v", got, err)
	}
}

func TestNewPreservesCollision(t *testing.T) {
	dir := t.TempDir()
	if example("no-defer").Save(dir, true) == nil {
		t.Fatal("不能把空目录当作可覆盖的同 ID 规则包")
	}
	path := filepath.Join(dir, "spec.md")
	write(t, path, "已有规范")
	if example("no-defer").Save(dir, false) == nil {
		t.Fatal("不应覆盖同名文件")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "已有规范" {
		t.Fatalf("原文件被改动：%q，错误：%v", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("残留文件：%v，错误：%v", entries, err)
	}
}

func TestRollbackAfterMove(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "no-defer")
	b := example("no-defer")
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	// 模拟旧目录已移走，但新目录无法就位。
	if err := b.swap(dir, filepath.Join(root, "missing")); err == nil {
		t.Fatal("新目录不存在，应回滚")
	}
	checkBundle(t, dir, b)
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
		t.Fatalf("回滚后残留目录：%v，错误：%v", entries, err)
	}
}

func TestRollbackPreservesBothCauses(t *testing.T) {
	_, invalid := Load("")
	cleanup := &os.PathError{Op: "remove", Path: "dir", Err: os.ErrPermission}
	err := withRollback(invalid, cleanup)
	var pathErr *os.PathError
	zh, _ := i18n.Match("zh-CN")
	if !errors.Is(err, invalid) || !errors.Is(err, os.ErrPermission) || !errors.As(err, &pathErr) ||
		pathErr != cleanup || zh.Error(err) != "目录不能为空\n"+cleanup.Error() {
		t.Fatalf("rollback: %v", err)
	}
}

func TestRollbackOnCleanup(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "no-defer")
	b := example("no-defer")
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	// 模拟校验后出现额外文件，旧目录无法清理。
	extra := filepath.Join(dir, "notes.md")
	write(t, extra, "保留")
	zh, _ := i18n.Match("zh-CN")
	if err := b.swap(dir, ""); err == nil || !strings.Contains(zh.Error(err), "必须且只能包含") {
		t.Fatalf("旧目录清理失败，应回滚并提示额外文件：%v", err)
	}
	if got, err := Load(dir); err != nil || got != b {
		t.Fatalf("未恢复旧包：%+v，错误：%v", got, err)
	}
	if got, err := os.ReadFile(extra); err != nil || string(got) != "保留" {
		t.Fatalf("额外文件被改动：%q，错误：%v", got, err)
	}
}

func TestList(t *testing.T) {
	root := filepath.Join(t.TempDir(), "bundles")
	if ids, err := List(root); err != nil || len(ids) != 0 {
		t.Fatalf("根目录不存在：%v，错误：%v", ids, err)
	}
	for _, id := range []string{"z", "a", "incomplete"} {
		if err := example(id).Save(filepath.Join(root, id), false); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "incomplete", "spec.md"), "旧的纯文本规范")
	write(t, filepath.Join(root, "other"), "非目录")
	if err := example("outside").Save(filepath.Join(root, "alias"), false); err != nil {
		t.Fatal(err)
	}
	if ids, err := List(root); err != nil || !slices.Equal(ids, []string{"a", "z"}) {
		t.Fatalf("规则包列表：%v，错误：%v", ids, err)
	}
}

func TestRejectLinks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "real")
	b := example("no-defer")
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("当前环境不能创建符号链接：%v", err)
	}
	if _, err := Load(link); err == nil || b.Save(link, true) == nil || Delete(link) == nil {
		t.Fatal("不能跟随目录链接")
	}
	if b.Save(filepath.Join(link, "child"), false) == nil {
		t.Fatal("不能在链接目录下创建规则包")
	}
	checkBundle(t, dir, b)
	outside := filepath.Join(root, "outside")
	spec := filepath.Join(dir, "spec.md")
	if err := os.Rename(spec, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, spec); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || b.Save(dir, true) == nil || Delete(dir) == nil {
		t.Fatal("不能跟随文件链接")
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != b.Spec {
		t.Fatalf("外部文件被改动：%q，错误：%v", got, err)
	}
}
