package main

import "errors"

const defaultBaseURL = "https://api.openai.com/v1"

type llmConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

// loadLLMConfig 读取模型配置；--model 参数优先于环境变量 VICRULEFORGE_MODEL。
func loadLLMConfig(modelFlag string, getenv func(string) string) (llmConfig, error) {
	c := llmConfig{BaseURL: getenv("OPENAI_BASE_URL"), APIKey: getenv("OPENAI_API_KEY")}
	c.Model = modelFlag
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	if c.Model == "" {
		c.Model = getenv("VICRULEFORGE_MODEL")
	}
	if c.APIKey == "" {
		return c, errors.New("未设置环境变量 OPENAI_API_KEY")
	}
	if c.Model == "" {
		return c, errors.New("未指定模型：用 --model 参数或环境变量 VICRULEFORGE_MODEL")
	}
	return c, nil
}
