// Package lang 定义语言插件接口。流水线只通过这个接口接触具体语言。
package lang

import (
	"sort"
	"strconv"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// DefaultID 是新建规则和读取旧版无语言草稿时的默认语言。
const DefaultID = "go"

type Language interface {
	// ID 是 ast-grep 的语言标识，例如 "go"。
	ID() string
	// Extensions 是该语言源文件的扩展名，带点号；第一个用于写临时用例文件。
	Extensions() []string
	// Normalize 把代码片段补全成能被完整解析的源码。
	Normalize(snippet string) (string, error)
	// Check 检查补全后的源码有没有语法错误。
	Check(src string) error
	// PromptHints 返回注入生成和修复阶段 prompt 的语言提示。
	PromptHints() string
}

type Registry struct {
	langs map[string]Language
}

func NewRegistry(langs ...Language) *Registry {
	r := &Registry{langs: map[string]Language{}}
	for _, l := range langs {
		r.langs[l.ID()] = l
	}
	return r
}

func (r *Registry) Get(id string) (Language, error) {
	l, ok := r.langs[id]
	if !ok {
		return nil, i18n.NewError("lang.unsupported", i18n.Data{"ID": strconv.Quote(id), "Available": r.IDs()})
	}
	return l, nil
}

func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.langs))
	for id := range r.langs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
