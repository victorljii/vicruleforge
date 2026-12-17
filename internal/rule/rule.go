// Package rule 负责拼装、校验 ast-grep 规则文件，以及生成测试文件。
package rule

import (
	"bytes"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

type Meta struct {
	ID       string
	Language string
	Severity string
	Message  string
}

// Problems 在展示前保留每条校验错误的参数和原因链。
type Problems []error

func (p Problems) Unwrap() []error { return p }
func (p Problems) Error() string   { return p.Localize(i18n.Locale{}) }

func (p Problems) Localize(l i18n.Locale) string {
	messages := make([]string, len(p))
	for i, item := range p {
		messages[i] = l.Error(item)
	}
	return strings.Join(messages, l.T("rule.separator"))
}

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
		p = append(p, i18n.NewError("rule.invalid_id", i18n.Data{"ID": m.ID}))
	}
	if m.Language == "" {
		p = append(p, i18n.NewError("rule.missing_language"))
	}
	if !ValidSeverity(m.Severity) {
		p = append(p, i18n.NewError("rule.invalid_severity", i18n.Data{"Severity": m.Severity}))
	}
	if strings.TrimSpace(m.Message) == "" {
		p = append(p, i18n.NewError("rule.missing_message"))
	}
	return p
}

// Assemble 把规则主体（只含 rule、constraints、utils）和元信息拼成完整的规则文件。
func Assemble(meta Meta, body string) (string, error) {
	problems := meta.Validate()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", append(problems, i18n.Wrap(err, "rule.invalid_body_yaml"))
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", append(problems, i18n.NewError("rule.body_mapping"))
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
			problems = append(problems, i18n.NewError("rule.forbidden_field", i18n.Data{"Field": k}))
		case !bodyKeys[k]:
			problems = append(problems, i18n.NewError("rule.unexpected_field", i18n.Data{"Field": k}))
		case k == "rule":
			hasRule = true
			if v.Kind != yaml.MappingNode {
				problems = append(problems, i18n.NewError("rule.rule_mapping"))
			}
		}
	}
	if !hasRule {
		problems = append(problems, i18n.NewError("rule.missing_rule"))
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
