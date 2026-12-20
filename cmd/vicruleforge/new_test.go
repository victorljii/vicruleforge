package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/home"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

var cannedByStage = map[string]string{
	"triage": `{"verdict":"expressible","reason":"语法结构","limitations":[],` +
		`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在 for 循环里直接 defer"}`,
	"synthesize": `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n` +
		`    kind: for_statement\n    stopBy:\n      kind: func_literal\n","rationale":"r",` +
		`"extra_cases":[]}`,
	"suggest": `{"cases":[{"title":"循环里","code":"for {\n\tdefer x()\n}"},{"title":"坏的","code":"func ( {"}]}`,
}

func checkPurposeLog(t *testing.T, path, purpose, convention string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entry llmRecord
	if err := json.Unmarshal(data, &entry); err != nil || len(entry.Request.Messages) == 0 {
		t.Fatalf("无效模型请求 %s: %v", path, err)
	}
	prompt := entry.Request.Messages[0].Content
	if !strings.Contains(prompt, "<purpose>\n"+purpose+"\n</purpose>") ||
		!strings.Contains(prompt, "<convention>\n"+convention+"\n</convention>") {
		t.Fatalf("%s 中目的与规范未正确分离：%s", path, prompt)
	}
}

func TestForgeSuggestWritesRunLog(t *testing.T) {
	srv := fakeModel(t)
	defer srv.Close()
	runs := t.TempDir()
	var errb bytes.Buffer
	f := &forge{
		cfg: llmConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"},
		ag:  &astgrep.Runner{}, runsDir: runs, stderr: &errb,
	}
	sugs, err := f.suggest(context.Background(), golang.New(), wizard.SuggestRequest{
		ID: "example", Spec: "for 循环里禁止 defer", Purpose: "避免资源累积", Expect: draft.ExpectInvalid,
		Existing: []draft.Case{{Expect: draft.ExpectValid, Code: "x()\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sugs) != 1 || sugs[0].Title != "循环里" {
		t.Fatalf("sugs = %+v", sugs)
	}
	if !strings.Contains(errb.String(), "坏的") {
		t.Fatalf("应当提示丢弃的用例：%s", errb.String())
	}
	logs, _ := filepath.Glob(filepath.Join(runs, "example", "*-suggest", "*-llm-suggest.json"))
	if len(logs) != 1 {
		t.Fatalf("运行记录里应当有一条 llm-suggest，实际 %v", logs)
	}
	checkPurposeLog(t, logs[0], "避免资源累积", "for 循环里禁止 defer")
}

func fakeModel(t *testing.T) *httptest.Server {
	return modelWithReplies(t, cannedByStage)
}

func modelWithReplies(t *testing.T, replies map[string]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ResponseFormat struct {
				JSONSchema struct {
					Name string `json:"name"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("解析请求失败：%v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		content, ok := replies[body.ResponseFormat.JSONSchema.Name]
		if !ok {
			t.Errorf("意外的阶段 %q", body.ResponseFormat.JSONSchema.Name)
			http.Error(w, "unknown", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
}

func TestNewJVMLanguages(t *testing.T) {
	ag := astgreptest.Runner(t)
	t.Setenv(astgrep.EnvBin, ag.Bin)
	t.Setenv("OPENAI_API_KEY", "test")
	t.Setenv("VICRULEFORGE_MODEL", "fake")
	for _, tt := range []struct {
		id, ext, bad, good, kind, loop string
	}{
		{"java", ".java", "for (User u : users) { repo.save(u); }", "repo.save(u);", "method_invocation", "enhanced_for_statement"},
		{"kotlin", ".kt", "for (u in users) { repo.save(u) }", "repo.save(u)", "call_expression", "for_statement"},
	} {
		t.Run(tt.id, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(home.EnvHome, dir)
			bad, good := filepath.Join(dir, "Bad"+tt.ext), filepath.Join(dir, "Good"+tt.ext)
			for path, src := range map[string]string{bad: tt.bad, good: tt.good} {
				if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			body := "rule:\n  kind: " + tt.kind + "\n  inside:\n    kind: " + tt.loop + "\n    stopBy: end\n"
			synth, err := json.Marshal(map[string]any{"rule_body_yaml": body, "rationale": "r", "extra_cases": []any{}})
			if err != nil {
				t.Fatal(err)
			}
			srv := modelWithReplies(t, map[string]string{"triage": cannedByStage["triage"], "synthesize": string(synth)})
			defer srv.Close()
			t.Setenv("OPENAI_BASE_URL", srv.URL)
			var out, errb bytes.Buffer
			code := run([]string{"new", "loop-call", "--locale", "zh-CN", "--lang", tt.id, "--spec", "禁止循环内调用方法",
				"--bad", bad, "--good", good}, &out, &errb)
			if code != 0 || !strings.Contains(out.String(), "language: "+tt.id) ||
				!strings.Contains(out.String(), tt.bad) || !strings.Contains(errb.String(), "校验通过：2 条") {
				t.Fatalf("退出码 %d：%s\n%s", code, out.String(), errb.String())
			}
			spec, err := os.ReadFile(filepath.Join(bundlesDir(dir), "loop-call", "spec.md"))
			if err != nil || string(spec) != "## Specification\n\n禁止循环内调用方法\n" {
				t.Fatalf("未填写目的时只应写入规范：%q，%v", spec, err)
			}
		})
	}
}

func TestNewEndToEnd(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("VICRULEFORGE_LOCALE", "")
	ag := astgreptest.Runner(t)
	srv := fakeModel(t)
	defer srv.Close()
	t.Setenv(astgrep.EnvBin, ag.Bin)
	const apiKey = "sk-test-secret-123"
	t.Setenv("OPENAI_API_KEY", apiKey)
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("VICRULEFORGE_MODEL", "fake")
	dataDir := t.TempDir()
	t.Setenv(home.EnvHome, dataDir)

	bad := filepath.Join(t.TempDir(), "bad.go")
	src := "package p\n\nfunc f(ps []string) {\n\tfor _, p := range ps {\n\t\tdefer use(p)\n\t}\n}\n"
	if err := os.WriteFile(bad, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	extra := t.TempDir()
	args := []string{"new", "no-defer-in-loop", "--spec", "for 循环里禁止 defer", "--bad", bad, "--output", extra, "--purpose", "避免资源累积"}
	code := run(args, &out, &errb)
	if code != 0 {
		t.Fatalf("退出码 = %d\nstderr:\n%s", code, errb.String())
	}
	wants := []string{
		"# no-defer-in-loop.yml", "func_literal", "# no-defer-in-loop-test.yml",
	}
	for _, want := range wants {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout 缺少 %q：\n%s", want, out.String())
		}
	}
	for _, want := range []string{"No valid examples", "Run log:", "Saved rule bundle:", "Saved extra copy:"} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("stderr 缺少 %q：\n%s", want, errb.String())
		}
	}
	ruleYAML, testsYAML, ok := strings.Cut(out.String(), "# no-defer-in-loop-test.yml\n")
	var rule struct{ ID, Message string }
	var tests struct{ ID string }
	if !ok || yaml.Unmarshal([]byte(ruleYAML), &rule) != nil || yaml.Unmarshal([]byte(testsYAML), &tests) != nil ||
		rule.ID != args[1] || tests.ID != args[1] || rule.Message != "不要在 for 循环里直接 defer" {
		t.Fatalf("英文界面下 stdout 仍应包含原文规则和用例 YAML：%s", &out)
	}
	checkNewBundleCopies(t, dataDir, extra, args[3])
	checkNewRunLogs(t, dataDir, apiKey, args[3])
	errb.Reset()
	if run(append(args, "--yes"), &out, &errb) != exitError || !strings.Contains(errb.String(), "--overwrite") {
		t.Fatalf("--yes 不能授权覆盖已有包：%s", &errb)
	}
	errb.Reset()
	if run(append(args, "--overwrite", "--locale", "zh-CN"), &out, &errb) != exitOK ||
		!strings.Contains(errb.String(), "没有提供合规示例") {
		t.Fatalf("显式授权更新：%s", &errb)
	}
}

func checkNewBundleCopies(t *testing.T, dataDir, extra, spec string) {
	t.Helper()
	wantDoc := "## Purpose\n\n避免资源累积\n\n## Specification\n\n" + spec + "\n"
	for _, name := range []string{"rule.yml", "test.yml", "spec.md"} {
		mainFile := filepath.Join(dataDir, "bundles", "no-defer-in-loop", name)
		a, err := os.ReadFile(mainFile)
		if err != nil || len(a) == 0 {
			t.Fatalf("主副本 %s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(extra, "no-defer-in-loop", name))
		if err != nil || !bytes.Equal(a, b) || (name == "spec.md" && string(a) != wantDoc) {
			t.Fatalf("额外副本或规范不一致 %s: %v", name, err)
		}
	}
}

func checkNewRunLogs(t *testing.T, dataDir, apiKey, spec string) {
	t.Helper()
	runs, _ := filepath.Glob(filepath.Join(dataDir, "runs", "no-defer-in-loop", "*-new", "*-result.json"))
	if len(runs) != 1 {
		t.Fatalf("运行记录里应当有一个 result 文件，实际 %v", runs)
	}
	runDir := filepath.Dir(runs[0])
	llmLogs, _ := filepath.Glob(filepath.Join(runDir, "*-llm-triage.json"))
	if len(llmLogs) < 1 {
		t.Fatalf("运行目录里应当有 llm-triage 记录，实际 %v", llmLogs)
	}
	checkPurposeLog(t, llmLogs[0], "避免资源累积", spec)
	agLogs, _ := filepath.Glob(filepath.Join(runDir, "*-astgrep.json"))
	if len(agLogs) < 1 {
		t.Fatalf("运行目录里应当有 astgrep 记录，实际 %v", agLogs)
	}
	entries, err := os.ReadDir(runDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(runDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), apiKey) {
			t.Errorf("运行记录 %s 不应包含 API 密钥", e.Name())
		}
	}
}

func TestCommandLocaleHelp(t *testing.T) {
	tempDrafts(t)
	t.Chdir(t.TempDir())
	t.Setenv("VICRULEFORGE_LOCALE", "")
	for _, tt := range []struct {
		command, english, chinese string
	}{
		{"new", "new <rule-name>", "new <规则名>"},
		{"new", "Target language", "目标语言"},
		{"new", "--purpose", "--purpose"},
		{"refine", "--purpose", "--purpose"},
		{"refine", "refine <rule-name>", "refine <规则名>"},
		{"refine", "--overwrite", "--overwrite"},
		{"export", "export <rule-name>", "export <规则名>"},
		{"export", "--output", "--output"},
		{"refine", "up to 2 additional", "另有最多 2 轮规则纠错"},
		{"list", "List rule bundles", "列出正式规则包"},
		{"show", "show <rule-name>", "show <规则名>"},
		{"delete", "Skip confirmation", "跳过删除确认"},
		{"info", "Show version", "查看工具"},
		{"draft", "Manage local rule drafts", "管理本地规则草稿"},
		{"draft list", "List drafts", "按最近更新时间列出草稿"},
		{"draft delete", "delete <rule-name>", "delete <规则名>"},
	} {
		for _, zh := range []bool{false, true} {
			args := append(strings.Fields(tt.command), "--help")
			want := tt.english
			if zh {
				args = append(args, "--locale", "zh-CN")
				want = tt.chinese
			}
			var out, stderr bytes.Buffer
			if code := run(args, &out, &stderr); code != exitOK || !strings.Contains(out.String(), want) {
				t.Errorf("%v：退出码 %d，帮助缺少 %q：%s %s", args, code, want, &out, &stderr)
			}
		}
	}
}

func TestNewRequiresRuleName(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"new"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
}

func TestNewArgumentErrors(t *testing.T) {
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = old })
	bad := filepath.Join(t.TempDir(), "bad.go")
	if err := os.WriteFile(bad, []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"new", "x", "--max-repair", "-1"}, "--max-repair 必须非负"},
		{[]string{"new", "Bad Name"}, "规则名"},
		{[]string{"new", "x", "--yes"}, "--yes 需要同时给出 --spec"},
		{[]string{"new", "x", "--purpose", "目的", "--yes"}, "--yes 需要同时给出 --spec"},
		{[]string{"new", "x", "--spec", "规则\n## Purpose\n注入", "--yes"}, "## "},
		{[]string{"new", "x", "--spec", "规范", "--purpose", "目的\n## Notes", "--yes"}, "## "},
		{[]string{"new", "x", "--spec", "规范", "--purpose", "目的\n## "}, "## "},
		{[]string{"refine", "x", "--spec", "## 新要求", "--yes"}, "## "},
		{[]string{"refine", "x", "--spec", "新要求\r\n## ", "--yes"}, "## "},
		{[]string{"refine", "x", "--purpose", "## 目的", "--yes"}, "## "},
		{[]string{"new", "x", "--severity", "fatal"}, "--severity"},
		{[]string{"new", "x", "--lang", "swift"}, "不支持的语言"},
		{[]string{"new", "x"}, "交互向导"},
		{[]string{"new", "x", "--spec", "禁止 X"}, "交互向导"},
		{[]string{"new", "x", "--bad", bad}, "交互向导"},
	}
	for _, tt := range tests {
		var out, errb bytes.Buffer
		if code := run(append(tt.args, "--locale", "zh-CN"), &out, &errb); code != 1 || !strings.Contains(errb.String(), tt.want) {
			t.Errorf("%v: 退出码 = %d，stderr = %q，应当包含 %q", tt.args, code, errb.String(), tt.want)
		}
	}
}

func TestUnknownCommandExitsWithOne(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--locale", "zh-CN", "nope"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
	if !strings.Contains(errb.String(), "错误") {
		t.Fatalf("stderr = %q", errb.String())
	}
}

func TestSeedCasesUsesIsLocalForDotDotFilename(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "work")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(cwd, "..notes.go")
	outside := filepath.Join(root, "outside.go")
	cases := seedCases(cwd, draft.ExpectInvalid, []sourceFile{
		{path: local, code: "a"},
		{path: outside, code: "b"},
	})
	if len(cases) != 2 || cases[0].Source != "..notes.go" || cases[1].Source != filepath.ToSlash(outside) {
		t.Fatalf("cases = %+v", cases)
	}
}
