package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const defaultBaseURL = "https://api.openai.com/v1"

const (
	configFileName     = ".vicruleforge.yaml"
	homeConfigFileName = "config.yaml"
)

type llmConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

// fileConfig 是配置文件的内容。这个文件含密钥，不要提交到 git。
type fileConfig struct {
	BaseURL string `yaml:"base_url"`
	Model   string `yaml:"model"`
	APIKey  string `yaml:"api_key"`
}

// configFiles 按优先级返回配置文件：当前目录的 .vicruleforge.yaml，然后是数据目录的 config.yaml。
func configFiles(cwd, dataDir string) []string {
	return []string{filepath.Join(cwd, configFileName), filepath.Join(dataDir, homeConfigFileName)}
}

// loadLLMConfig 按优先级读取模型配置：命令行参数、环境变量、files 里靠前的配置文件。
func loadLLMConfig(modelFlag string, files []string, getenv func(string) string) (llmConfig, error) {
	var file fileConfig
	for _, p := range files {
		fc, err := readFileConfig(p)
		if err != nil {
			return llmConfig{}, err
		}
		file.BaseURL = firstNonEmpty(file.BaseURL, fc.BaseURL)
		file.Model = firstNonEmpty(file.Model, fc.Model)
		file.APIKey = firstNonEmpty(file.APIKey, fc.APIKey)
	}
	c := llmConfig{
		BaseURL: firstNonEmpty(getenv("OPENAI_BASE_URL"), file.BaseURL),
		APIKey:  firstNonEmpty(getenv("OPENAI_API_KEY"), file.APIKey),
		Model:   firstNonEmpty(modelFlag, firstNonEmpty(getenv("VICRULEFORGE_MODEL"), file.Model)),
	}
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	if c.APIKey == "" {
		return c, i18n.NewError("cmd.config.missing_key", i18n.Data{"Files": strings.Join(files, ", ")})
	}
	if c.Model == "" {
		return c, i18n.NewError("cmd.config.missing_model", i18n.Data{"Files": strings.Join(files, ", ")})
	}
	return c, nil
}

func readFileConfig(path string) (fileConfig, error) {
	var c fileConfig
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, i18n.Wrap(err, "cmd.config.read", i18n.Data{"Path": path})
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, i18n.Wrap(err, "cmd.config.invalid", i18n.Data{"Path": path})
	}
	return c, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
