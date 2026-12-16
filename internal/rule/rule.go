// Package rule 负责拼装、校验 ast-grep 规则文件，以及生成测试文件。
package rule

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Meta struct {
	ID       string
	Language string
	Severity string
	Message  string
}

type Problems []string

func (p Problems) Error() string { return strings.Join(p, "；") }

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	severities    = map[string]bool{"error": true, "warning": true, "info": true, "hint": true}
	bodyKeys      = map[string]bool{"rule": true, "constraints": true, "utils": true}
	forbiddenKeys = map[string]bool{"fix": true, "transform": true, "rewriters": true}
)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func ValidSeverity(s string) bool { return severities[s] }

func (m Meta) Validate() Problems {
	var p Problems
	if !ValidID(m.ID) {
		p = append(p, fmt.Sprintf("规则 ID %q 只能包含小写字母、数字和连字符，且以字母或数字开头", m.ID))
	}
	if m.Language == "" {
		p = append(p, "缺少 language")
	}
	if !ValidSeverity(m.Severity) {
		p = append(p, fmt.Sprintf("severity %q 必须是 error、warning、info、hint 之一", m.Severity))
	}
	if strings.TrimSpace(m.Message) == "" {
		p = append(p, "缺少 message")
	}
	return p
}

// Assemble 把规则主体（只含 rule、constraints、utils）和元信息拼成完整的规则文件。
func Assemble(meta Meta, body string) (string, error) {
	problems := meta.Validate()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", append(problems, "规则主体不是合法 YAML："+err.Error())
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", append(problems, "规则主体必须是一个 YAML 映射")
	}
	m := doc.Content[0]
	if problems = append(problems, bodyProblems(m)...); len(problems) > 0 {
		return "", problems
	}
	out := &yaml.Node{Kind: yaml.MappingNode}
	for _, kv := range [][2]string{
		{"id", meta.ID}, {"language", meta.Language},
		{"severity", meta.Severity}, {"message", meta.Message},
	} {
		out.Content = append(out.Content, str(kv[0]), str(kv[1]))
	}
	out.Content = append(out.Content, m.Content...)
	return encode(out)
}

func bodyProblems(m *yaml.Node) Problems {
	var problems Problems
	hasRule := false
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		switch {
		case forbiddenKeys[k]:
			problems = append(problems, fmt.Sprintf("v0.1 不允许使用 %s", k))
		case !bodyKeys[k]:
			problems = append(problems, fmt.Sprintf("规则主体只能包含 rule、constraints、utils，出现了 %s", k))
		case k == "rule":
			hasRule = true
			if v.Kind != yaml.MappingNode {
				problems = append(problems, "rule 必须是一个映射")
			}
		}
	}
	if !hasRule {
		problems = append(problems, "缺少 rule")
	}
	return problems
}

func str(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func encode(v any) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}
