package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/home"
)

func TestRefineLocaleDiagnostics(t *testing.T) {
	tempDrafts(t)
	for _, tt := range []struct {
		args, want string
	}{
		{"new x --max-repair -1 --locale en", "--max-repair must be non-negative"},
		{"new x --yes --locale en", "--yes requires --spec"},
		{"refine example --yes --locale en", "Specify what to change"},
		{"refine example --yes --locale zh-CN", "指定改进内容"},
		{"refine example --purpose= --locale en", "--yes"},
		{"refine example --purpose=why --locale zh-CN", "--yes"},
		{"refine ./example --locale en", "rule name"},
		{"refine ../example --locale zh-CN", "规则名"},
		{"refine example --yes --spec x --overwrite --locale en", "--output"},
		{"refine example -o . --overwrite --locale zh-CN", "--yes"},
		{"refine example --yes --spec x --locale en", "Failed to read rule bundle"},
		{"refine example --yes --spec x --locale zh-CN", "读取规则包"},
	} {
		var out, stderr bytes.Buffer
		if code := run(strings.Fields(tt.args), &out, &stderr); code != exitError || out.Len() != 0 || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%s：退出码 %d，缺少 %q：%s %s", tt.args, code, tt.want, &out, &stderr)
		}
	}
}

func TestRefinePurpose(t *testing.T) {
	data := t.TempDir()
	t.Setenv(home.EnvHome, data)
	t.Setenv(astgrep.EnvBin, astgreptest.Runner(t).Bin)
	dir := makeExample(t, bundlesDir(data))
	before, err := bundle.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	before.RuleYAML = "# 保留手写注释\n" + before.RuleYAML
	if err := before.Save(dir, true); err != nil {
		t.Fatal(err)
	}
	const first = "\n## Additional specification\n\n- 附加一\n  续行\n"
	const both = first + "- 附加二\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--purpose", "目的"}, "## Purpose\n\n目的\n\n" + exampleSpec},
		{[]string{"--spec", "附加一\n续行"}, "## Purpose\n\n目的\n\n" + exampleSpec + first},
		{[]string{"--purpose", "新目的", "--spec", "附加二"}, "## Purpose\n\n新目的\n\n" + exampleSpec + both},
		{[]string{"--purpose="}, exampleSpec + both},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"refine", "example", "--yes", "--max-repair", "0"}, tc.args...)
		if code := run(args, &out, &stderr); code != exitOK {
			t.Fatalf("%v: %d %s", args, code, &stderr)
		}
		if b, err := bundle.Load(dir); err != nil || b.Spec != tc.want {
			t.Fatalf("%v: got %q, want %q, err %v", args, b.Spec, tc.want, err)
		} else if b.RuleYAML != before.RuleYAML || b.TestsYAML != before.TestsYAML {
			t.Fatalf("%v 只修改规范时不应重写规则或用例：%+v", args, b)
		}
	}
}

func TestRefineByIDOnly(t *testing.T) {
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
	args := []string{"refine", "example", "--bad", bad, "--spec", "还要禁止 y", "--purpose", "避免副作用", "--yes", "--locale=en"}
	if code := run(append(args, "--max-repair", "0"), &out, &errb); code != exitRepairExhausted || load(dir) != before {
		t.Fatalf("本地验证不通过不应覆盖原包：%d %s", code, &errb)
	}
	if code := run(args, &out, &errb); code != 0 || !strings.Contains(errb.String(), "Updated rule bundle:") {
		t.Fatalf("迭代失败：%d %s", code, &errb)
	}
	got := load(dir)
	tests, err := got.Tests()
	if err != nil || len(tests.Invalid) != 2 || tests.Invalid[0] != "x()" || !strings.Contains(got.TestsYAML, "# 原用例") ||
		!strings.Contains(tests.Invalid[1], "y()") || !strings.Contains(got.RuleYAML, "y()") ||
		got.Spec != "## Purpose\n\n避免副作用\n\n"+exampleSpec+"\n## Additional specification\n\n- 还要禁止 y\n" {
		t.Fatalf("原始规范和新旧用例应全部保留：%+v %v", got, err)
	}
	logs, err := filepath.Glob(filepath.Join(data, "runs", "example", "*-refine*", "*-llm-repair.json"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("迭代日志：%v %v", logs, err)
	}
	checkPurposeLog(t, logs[0], "避免副作用", "原始规范\n\n## Additional specification\n\n- 还要禁止 y")
	if code := run([]string{"refine", external, "--severity", "error", "--yes", "--max-repair", "0"}, &out, &errb); code != exitError {
		t.Fatal("不能直接迭代项目目录")
	}
	if load(dir) != got || load(external) != externalBefore {
		t.Fatal("拒绝外部路径时主包和项目副本都应保持不变")
	}
}

func TestRefineExportRequiresSeparateConsent(t *testing.T) {
	data, parent := t.TempDir(), t.TempDir()
	t.Setenv(home.EnvHome, data)
	t.Setenv(astgrep.EnvBin, astgreptest.Runner(t).Bin)
	primary := makeExample(t, bundlesDir(data))
	copyDir := makeExample(t, parent)
	load := func(dir string) bundle.Bundle {
		t.Helper()
		b, err := bundle.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := load(copyDir)
	var out, stderr bytes.Buffer
	args := []string{"refine", "example", "--yes", "--max-repair", "0", "-o", parent}
	if code := run(append(args, "--severity", "error"), &out, &stderr); code != exitError ||
		!strings.Contains(load(primary).RuleYAML, "severity: error") || load(copyDir) != before {
		t.Fatalf("--yes 只更新主包，导出冲突必须报错：%d %s", code, &stderr)
	}
	if code := run([]string{"export", "example", "-o", parent, "--overwrite"}, &out, &stderr); code != exitOK || load(copyDir) != load(primary) {
		t.Fatalf("应能单独重试导出：%d %s", code, &stderr)
	}
	if code := run(append(args, "--severity", "hint", "--overwrite"), &out, &stderr); code != exitOK ||
		!strings.Contains(load(copyDir).RuleYAML, "severity: hint") || load(copyDir) != load(primary) || out.Len() != 0 {
		t.Fatalf("显式授权应导出更新后的完整包：%d %s", code, &stderr)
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
	const shallow = "rule:\n  any:\n    - " + oldMatch + `    - all:
        - kind: identifier
        - pattern: $VAR
        - inside: {kind: argument_list}
        - inside:
            any:
              - kind: for_statement
              - kind: enhanced_for_statement
            stopBy: end
        - inside:
            kind: method_declaration
            stopBy: end
            has:
              pattern: $TYPE $VAR = $INIT;
constraints:
  TYPE:
    regex: 'Dao$'
`
	dir := filepath.Join(data, "bundles", id)
	src := bundle.Bundle{RuleYAML: original, TestsYAML: cases, Spec: "## Specification\n\n禁止在 for 循环中使用 Dao\n"}
	if err := src.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(data, "C4.java")
	if err := os.WriteFile(file, []byte(missed), 0o600); err != nil {
		t.Fatal(err)
	}
	// 重放：内层 has 只查直接子节点 → 重复键 → 仍漏报 → 扩大内层查找范围。
	duplicate := strings.Replace(shallow, "has:\n", "has: {kind: block}\n            has:\n", 1)
	repaired := strings.Replace(shallow, "has:\n", "has:\n              stopBy: end\n", 1)
	replies := []string{shallow, duplicate, shallow, repaired}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		var req struct{ Messages []struct{ Content string } }
		if i >= len(replies) || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Errorf("意外的修复请求 %d", i+1)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		prompt := req.Messages[1].Content
		for _, want := range []string{"user-invalid-5", "use(auditDao)", "local_variable_declaration", "Syntax tree:", "nested `has`"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("第 %d 次请求缺少 %q", i+1, want)
			}
		}
		if i == 2 && !strings.Contains(prompt, "last tested") {
			t.Error("重复键纠错时应明确保留前一轮漏报")
		}
		reply, _ := json.Marshal(map[string]string{"rule_body_yaml": replies[i], "rationale": "关联局部变量声明和实参"})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": string(reply)}}},
		})
	}))
	defer srv.Close()
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("OPENAI_API_KEY", "test")
	t.Setenv("VICRULEFORGE_MODEL", "fake")
	var out, stderr bytes.Buffer
	code := run([]string{"refine", id, "--bad", file, "--yes", "--locale", "zh-CN"}, &out, &stderr)
	if code != 0 || int(calls.Load()) != len(replies) || strings.Count(stderr.String(), "漏报 1 条，误报 0 条") != 3 ||
		!strings.Contains(stderr.String(), "规则纠错 1/2") || !strings.Contains(stderr.String(), "9 条用例全部符合预期") {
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
