package rule

import (
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// Split 将 Assemble 支持的单条规则拆为元信息和主体。未知字段必须在修复前拒绝，
// 否则模型可能通过删除原规则的配置让测试通过。
func Split(src string) (Meta, string, error) {
	dec := yaml.NewDecoder(strings.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return Meta{}, "", fmt.Errorf("原规则不是合法 YAML：%w", err)
	}
	if err := dec.Decode(&yaml.Node{}); err != io.EOF {
		return Meta{}, "", fmt.Errorf("原规则只能包含一个 YAML 文档")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || root.ShortTag() != "!!map" {
		return Meta{}, "", fmt.Errorf("原规则必须是一个 YAML 映射")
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
			return Meta{}, "", fmt.Errorf("原规则字段名 %q 必须是字符串", k.Value)
		}
		if seen[k.Value] {
			return Meta{}, "", fmt.Errorf("原规则字段 %q 重复", k.Value)
		}
		seen[k.Value] = true
		if dst := fields[k.Value]; dst != nil {
			if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" || v.Anchor != "" {
				return Meta{}, "", fmt.Errorf("原规则 %s 必须是无锚点的字符串", k.Value)
			}
			*dst = v.Value
		} else {
			body.Content = append(body.Content, k, v)
		}
	}
	if problems := append(meta.Validate(), bodyProblems(body)...); len(problems) > 0 {
		return Meta{}, "", fmt.Errorf("原规则不合法：%w", problems)
	}
	text, err := encode(body)
	return meta, text, err
}
