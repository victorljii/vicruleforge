package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadLLMConfig(t *testing.T) {
	c, err := loadLLMConfig("", env(map[string]string{
		"OPENAI_API_KEY": "k", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.BaseURL != defaultBaseURL || c.Model != "m-env" || c.APIKey != "k" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
	c, err = loadLLMConfig("m-flag", env(map[string]string{
		"OPENAI_API_KEY": "k", "OPENAI_BASE_URL": "http://x/v1", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.Model != "m-flag" || c.BaseURL != "http://x/v1" {
		t.Fatalf("参数应当优先于环境变量：%+v", c)
	}
}

func TestLoadLLMConfigErrors(t *testing.T) {
	if _, err := loadLLMConfig("m", env(nil)); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	_, err := loadLLMConfig("", env(map[string]string{"OPENAI_API_KEY": "k"}))
	if err == nil || !strings.Contains(err.Error(), "模型") {
		t.Fatalf("err = %v", err)
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{&stages.UnexpressibleError{Reason: "r"}, 2},
		{&pipeline.RepairExhaustedError{}, 3},
		{errors.New("x"), 1},
	}
	for _, tt := range tests {
		if got := exitCode(tt.err); got != tt.want {
			t.Errorf("exitCode(%T) = %d, want %d", tt.err, got, tt.want)
		}
	}
}
