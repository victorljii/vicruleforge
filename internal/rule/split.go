package rule

import (
	"io"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Split 将 Assemble 支持的单条规则拆为元信息和主体。未知字段必须在修复前拒绝，
// 否则模型可能通过删除原规则的配置让测试通过。
func Split(src string) (Meta, string, error) {
	dec := yaml.NewDecoder(strings.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return Meta{}, "", i18n.Wrap(err, "rule.invalid_source_yaml")
	}
	if err := dec.Decode(&yaml.Node{}); err != io.EOF {
		return Meta{}, "", i18n.NewError("rule.single_document")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || root.ShortTag() != "!!map" {
		return Meta{}, "", i18n.NewError("rule.source_mapping")
	}

	var meta Meta
	fields := map[string]*string{
		"id": &meta.ID, "language": &meta.Language, "severity": &meta.Severity, "message": &meta.Message,
	}
	body := &yaml.Node{Kind: yaml.MappingNode}
	seen := make(map[string]bool)
	for i := 0; i < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" {
			return Meta{}, "", i18n.NewError("rule.field_name", i18n.Data{"Field": k.Value})
		}
		if seen[k.Value] {
			return Meta{}, "", i18n.NewError("rule.duplicate_field", i18n.Data{"Field": k.Value})
		}
		seen[k.Value] = true
		if dst := fields[k.Value]; dst != nil {
			if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" || v.Anchor != "" {
				return Meta{}, "", i18n.NewError("rule.field_value", i18n.Data{"Field": k.Value})
			}
			*dst = v.Value
		} else {
			body.Content = append(body.Content, k, v)
		}
	}
	if problems := append(meta.Validate(), bodyProblems(body)...); len(problems) > 0 {
		return Meta{}, "", i18n.Wrap(problems, "rule.invalid_source")
	}
	text, err := encode(body)
	return meta, text, err
}
