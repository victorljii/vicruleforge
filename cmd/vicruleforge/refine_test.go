package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/home"
)

func TestRefineByIDAndPath(t *testing.T) {
	data := t.TempDir()
	t.Setenv(home.EnvHome, data)
	t.Setenv(astgrep.EnvBin, astgreptest.Runner(t).Bin)
	srv := modelWithReplies(t, map[string]string{"repair": `{"rule_body_yaml":"rule:\n  any:\n    - pattern: x()\n    - pattern: y()\n","rationale":"也检查 y"}`})
	defer srv.Close()
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("OPENAI_API_KEY", "test")
	t.Setenv("VICRULEFORGE_MODEL", "fake")
	dir := makeExample(t, filepath.Join(data, "bundles"))
	external := makeExample(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "test.yml"), []byte("id: example\ninvalid:\n  - x() # 原用例\nvalid: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.go")
	if err := os.WriteFile(bad, []byte("y()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	load := func(dir string) bundle.Bundle {
		b, err := bundle.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := load(dir)
	externalBefore := load(external)
	var out, errb bytes.Buffer
	args := []string{"refine", "example", "--bad", bad, "--spec", "还要禁止 y", "--yes"}
	if code := run(append(args, "--max-repair", "0"), &out, &errb); code != exitRepairExhausted || load(dir) != before {
		t.Fatalf("本地验证不通过不应覆盖原包：%d %s", code, &errb)
	}
	if code := run(args, &out, &errb); code != 0 {
		t.Fatalf("迭代失败：%d %s", code, &errb)
	}
	got := load(dir)
	tests, err := got.Tests()
	if err != nil || len(tests.Invalid) != 2 || tests.Invalid[0] != "x()" || !strings.Contains(got.TestsYAML, "# 原用例") ||
		!strings.Contains(tests.Invalid[1], "y()") || !strings.Contains(got.RuleYAML, "y()") ||
		!strings.HasPrefix(got.Spec, "原始规范") || !strings.Contains(got.Spec, "还要禁止 y") {
		t.Fatalf("原始规范和新旧用例应全部保留：%+v %v", got, err)
	}
	logs, err := filepath.Glob(filepath.Join(data, "runs", "example", "*-refine*", "*-llm-repair.json"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("迭代日志：%v %v", logs, err)
	}
	if code := run([]string{"refine", external, "--severity", "error", "--yes", "--max-repair", "0"}, &out, &errb); code != 0 {
		t.Fatalf("外部包迭代失败：%d %s", code, &errb)
	}
	other := load(external)
	if load(dir) != got || !strings.Contains(other.RuleYAML, "severity: error") || other.TestsYAML != externalBefore.TestsYAML {
		t.Fatalf("外部包应独立更新，纯元信息修改不应改写测试：%+v", other)
	}
}

// 真实 Java 扫描：旧用例只覆盖循环内声明/创建。新增循环外声明、循环内传参。
func TestRefineJavaDAO(t *testing.T) {
	t.Setenv(astgrep.EnvBin, astgreptest.Runner(t).Bin)
	data := t.TempDir()
	t.Setenv(home.EnvHome, data)
	const id = "dao-no-in-loop-java"
	const oldMatch = `all:
        - any:
            - kind: type_identifier
            - kind: scoped_type_identifier
        - regex: '.*Dao$'
        - any:
            - inside: {kind: local_variable_declaration, field: type}
            - inside: {kind: object_creation_expression, field: type}
            - inside: {kind: enhanced_for_statement, field: type}
        - inside:
            any:
              - kind: for_statement
              - kind: enhanced_for_statement
            stopBy: end
`
	const original = `id: dao-no-in-loop-java
language: java
severity: warning
message: 禁止在 for 循环中使用 Dao
rule:
  any:
    - ` + oldMatch
	const cases = `id: dao-no-in-loop-java
invalid:
  - 'class C1 { void m(){ for(UserDao d = new UserDao(); d.next(); ){} } }'
  - 'class C2 { void m(LogDao[] logs){ for(LogDao d : logs){ Object sink = d; } } }'
  - 'class C3 { void m(){ for(int i=0;i<1;i++){ for(int j=0;j<1;j++){ accept(new OrderDao()); } } } }'
  - 'class C4 { void m(){ for(int i=0;i<1;i += use(new AuditDao())){} } }'
valid:
  - 'class C5 { void m(){ for(UserDaoImpl d = new UserDaoImpl(); d.next(); ){} } }'
  - 'class C6 { void m(LogDAO[] logs){ for(LogDAO d : logs){ Object sink = d; } } }'
  - 'class C7 { void m(){ UserDao d = new UserDao(); for(int i=0;i<1;i++){ int j = i; } } }'
  - 'class C8 { void m(){ for(int i=0;i<1;i++){ String userDao = "OrderDao"; makeDao(); log(userDao); } } }'
`
	const missed = `class C4 {
    static class AuditDao {}
    int use(AuditDao d){ return 0; }
    void m() {
        AuditDao auditDao = new AuditDao();
        for (int i = 0; i < 1; i++) {
            use(auditDao);
        }
    }
}`
	const repaired = "rule:\n  any:\n    - " + oldMatch + `    - all:
        - kind: identifier
        - pattern: $VAR
        - inside: {kind: argument_list}
        - inside:
            any:
              - kind: for_statement
              - kind: enhanced_for_statement
            stopBy: end
            follows:
              stopBy: end
              pattern: $TYPE $VAR = $INIT;
constraints:
  TYPE:
    regex: 'Dao$'
`
	dir := filepath.Join(data, "bundles", id)
	src := bundle.Bundle{RuleYAML: original, TestsYAML: cases, Spec: "禁止在 for 循环中使用 Dao"}
	if err := src.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(data, "C4.java")
	if err := os.WriteFile(file, []byte(missed), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, err := json.Marshal(map[string]string{"rule_body_yaml": repaired, "rationale": "关联局部变量声明和实参"})
	if err != nil {
		t.Fatal(err)
	}
	srv := modelWithReplies(t, map[string]string{"repair": string(reply)})
	defer srv.Close()
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("OPENAI_API_KEY", "test")
	t.Setenv("VICRULEFORGE_MODEL", "fake")
	var out, stderr bytes.Buffer
	code := run([]string{"refine", id, "--bad", file, "--yes"}, &out, &stderr)
	if code != 0 || !strings.Contains(stderr.String(), "漏报 1 条，误报 0 条") || !strings.Contains(stderr.String(), "9 条用例全部符合预期") {
		t.Fatalf("迭代结果 %d：%s", code, &stderr)
	}
	b, err := bundle.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	tests, err := b.Tests()
	if err != nil || len(tests.Invalid) != 5 || len(tests.Valid) != 4 || strings.TrimSpace(tests.Invalid[4]) != missed {
		t.Fatalf("未保留全部用例：%+v %v", tests, err)
	}
}
