package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func noFiles(t *testing.T) []string {
	return []string{filepath.Join(t.TempDir(), configFileName)}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), configFileName)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadLLMConfig(t *testing.T) {
	c, err := loadLLMConfig("", noFiles(t), env(map[string]string{
		"OPENAI_API_KEY": "k", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.BaseURL != defaultBaseURL || c.Model != "m-env" || c.APIKey != "k" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
	c, err = loadLLMConfig("m-flag", noFiles(t), env(map[string]string{
		"OPENAI_API_KEY": "k", "OPENAI_BASE_URL": "http://x/v1", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.Model != "m-flag" || c.BaseURL != "http://x/v1" {
		t.Fatalf("参数应当优先于环境变量：%+v", c)
	}
}

func TestLoadLLMConfigFromFile(t *testing.T) {
	p := writeConfig(t, "base_url: http://file/v1\nmodel: m-file\napi_key: file-key\n")
	c, err := loadLLMConfig("", []string{p}, env(nil))
	if err != nil || c.BaseURL != "http://file/v1" || c.Model != "m-file" || c.APIKey != "file-key" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
	c, err = loadLLMConfig("", []string{p}, env(map[string]string{
		"OPENAI_API_KEY": "env-key", "OPENAI_BASE_URL": "http://env/v1", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.BaseURL != "http://env/v1" || c.Model != "m-env" || c.APIKey != "env-key" {
		t.Fatalf("环境变量应当优先于配置文件：%+v", c)
	}
}

func TestLoadLLMConfigEarlierFileWins(t *testing.T) {
	local := writeConfig(t, "model: m-local\n")
	global := writeConfig(t, "model: m-global\napi_key: global-key\n")
	c, err := loadLLMConfig("", []string{local, global}, env(nil))
	if err != nil || c.Model != "m-local" || c.APIKey != "global-key" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
}

func TestLoadLLMConfigRejectsBrokenFile(t *testing.T) {
	p := writeConfig(t, "model: [\n")
	_, err := loadLLMConfig("", []string{p}, env(map[string]string{"OPENAI_API_KEY": "k"}))
	if err == nil || !strings.Contains(err.Error(), configFileName) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadLLMConfigErrors(t *testing.T) {
	if _, err := loadLLMConfig("m", noFiles(t), env(nil)); err == nil ||
		!strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	_, err := loadLLMConfig("", noFiles(t), env(map[string]string{"OPENAI_API_KEY": "k"}))
	if err == nil || !strings.Contains(err.Error(), "No model specified") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigLocaleDiagnostics(t *testing.T) {
	store := tempDrafts(t)
	t.Chdir(t.TempDir())
	t.Setenv("VICRULEFORGE_MODEL", "")
	for _, tt := range []struct {
		locale, key, want string
	}{
		{"en", "", "API key not set"},
		{"zh-CN", "", "未设置 API key"},
		{"en", "test", "No model specified"},
		{"zh-CN", "test", "未指定模型"},
	} {
		t.Setenv("OPENAI_API_KEY", tt.key)
		var out, stderr bytes.Buffer
		code := run([]string{"new", "example", "--spec", "avoid x", "--yes", "--locale", tt.locale}, &out, &stderr)
		if code != exitError || out.Len() != 0 || !strings.Contains(stderr.String(), tt.want) ||
			!strings.Contains(stderr.String(), configFileName) || !strings.Contains(stderr.String(), filepath.Join(filepath.Dir(store.Dir), homeConfigFileName)) {
			t.Errorf("%s：退出码 %d，缺少 %q 或配置路径：%s %s", tt.locale, code, tt.want, &out, &stderr)
		}
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{&stages.UnexpressibleError{Reason: "r"}, 2},
		{&pipeline.RepairExhaustedError{}, 3},
		{wizard.ErrAborted, 4},
		{errors.New("x"), 1},
	}
	for _, tt := range tests {
		if got := exitCode(tt.err); got != tt.want {
			t.Errorf("exitCode(%T) = %d, want %d", tt.err, got, tt.want)
		}
	}
}
