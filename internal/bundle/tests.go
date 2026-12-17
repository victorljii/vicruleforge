package bundle

import (
	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// MergeTests 只追加验证结果中新增的部分。校验时可能给原片段补了包名、类或函数，
// 不能用这些临时包装覆盖用户手写的用例和注释。
func (b Bundle) MergeTests(verified string) (string, error) {
	before, err := b.Tests()
	if err != nil {
		return "", err
	}
	after, err := (Bundle{TestsYAML: verified}).Tests()
	if err != nil {
		return "", err
	}
	if before.ID != after.ID || len(after.Valid) < len(before.Valid) || len(after.Invalid) < len(before.Invalid) {
		return "", i18n.NewError("bundle.invalid_revision")
	}
	if len(after.Valid) == len(before.Valid) && len(after.Invalid) == len(before.Invalid) {
		return b.TestsYAML, nil
	}
	var doc yaml.Node
	if err := decode(b.TestsYAML, &doc); err != nil {
		return "", err
	}
	root := doc.Content[0]
	for _, group := range []struct {
		key   string
		added []string
	}{
		{"invalid", after.Invalid[len(before.Invalid):]},
		{"valid", after.Valid[len(before.Valid):]},
	} {
		if len(group.added) == 0 {
			continue
		}
		var seq *yaml.Node
		for i := 0; i+1 < len(root.Content); i += 2 {
			if root.Content[i].Value == group.key {
				seq = root.Content[i+1]
				break
			}
		}
		if seq == nil {
			seq = &yaml.Node{Kind: yaml.SequenceNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: group.key}, seq)
		}
		if seq.Kind != yaml.SequenceNode {
			return "", i18n.NewError("bundle.invalid_case_list", i18n.Data{"Group": group.key})
		}
		seq.Style = 0
		for _, code := range group.added {
			seq.Content = append(seq.Content, &yaml.Node{
				Kind: yaml.ScalarNode, Tag: "!!str", Value: code, Style: yaml.LiteralStyle,
			})
		}
	}
	data, err := yaml.Marshal(&doc)
	return string(data), err
}
