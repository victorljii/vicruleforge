package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
)

var cannedByStage = map[string]string{
	"triage": `{"verdict":"expressible","reason":"语法结构","limitations":[],` +
		`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在 for 循环里直接 defer"}`,
	"synthesize": `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n` +
		`    kind: for_statement\n    stopBy:\n      kind: func_literal\n","rationale":"r",` +
		`"extra_cases":[]}`,
}

func fakeModel(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ResponseFormat struct {
				JSONSchema struct {
					Name string `json:"name"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		content, ok := cannedByStage[body.ResponseFormat.JSONSchema.Name]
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

func TestNewEndToEnd(t *testing.T) {
	ag := astgreptest.Runner(t)
	srv := fakeModel(t)
	defer srv.Close()
	t.Setenv(astgrep.EnvBin, ag.Bin)
	const apiKey = "sk-test-secret-123"
	t.Setenv("OPENAI_API_KEY", apiKey)
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("VICRULEFORGE_MODEL", "fake")

	repo := t.TempDir()
	bad := filepath.Join(repo, "bad.go")
	src := "package p\n\nfunc f(ps []string) {\n\tfor _, p := range ps {\n\t\tdefer use(p)\n\t}\n}\n"
	if err := os.WriteFile(bad, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	code := run([]string{"new", "for 循环里禁止 defer", "--bad", bad, "--repo", repo}, &out, &errb)
	if code != 0 {
		t.Fatalf("退出码 = %d\nstderr:\n%s", code, errb.String())
	}
	wants := []string{
		"# rules/no-defer-in-loop.yml", "func_literal", "# rule-tests/no-defer-in-loop-test.yml",
	}
	for _, want := range wants {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout 缺少 %q：\n%s", want, out.String())
		}
	}
	if !strings.Contains(errb.String(), "没有提供合规示例") {
		t.Errorf("stderr 应当提示缺少合规示例：\n%s", errb.String())
	}
	runs, _ := filepath.Glob(filepath.Join(repo, ".vicruleforge", "runs", "*", "*-result.json"))
	if len(runs) != 1 {
		t.Fatalf("运行记录里应当有一个 result 文件，实际 %v", runs)
	}
	runDir := filepath.Dir(runs[0])
	llmLogs, _ := filepath.Glob(filepath.Join(runDir, "*-llm-triage.json"))
	if len(llmLogs) < 1 {
		t.Fatalf("运行目录里应当有 llm-triage 记录，实际 %v", llmLogs)
	}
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

func TestNewRequiresSpec(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"new"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
}

func TestUnknownCommandExitsWithOne(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"nope"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
	if !strings.Contains(errb.String(), "错误") {
		t.Fatalf("stderr = %q", errb.String())
	}
}
