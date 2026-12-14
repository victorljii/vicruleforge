// Package home 解析 VicRuleForge 的全局数据目录，草稿、运行记录和配置都放在这里。
package home

import (
	"fmt"
	"os"
	"path/filepath"
)

const EnvHome = "VICRULEFORGE_HOME"

// Dir 返回数据目录：环境变量 VICRULEFORGE_HOME，否则用户配置目录下的 vicruleforge。
func Dir(getenv func(string) string) (string, error) {
	if d := getenv(EnvHome); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("找不到用户配置目录，请用环境变量 %s 指定数据目录：%w", EnvHome, err)
	}
	return filepath.Join(base, "vicruleforge"), nil
}
