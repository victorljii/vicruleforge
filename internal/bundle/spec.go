package bundle

import (
	"strings"
	"unicode"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const (
	purposeHeading    = "## Purpose"
	specHeading       = "## Specification"
	additionalHeading = "## Additional specification"
)

// SpecDocument 是可编辑的规范。Bundle.Spec 仍保留文件原文，供导出和指纹校验。
type SpecDocument struct {
	Purpose, Spec string
	Additional    []string
}

func cleanText(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// ValidateSpecText 防止输入的正文被当作另一段标题。
func ValidateSpecText(text string) error {
	// 保留末尾空格，否则末行的「## 」会在校验前变成「##」。
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	if strings.HasPrefix(text, "## ") || strings.Contains(text, "\n## ") {
		return i18n.NewError("bundle.spec_heading")
	}
	return nil
}

// Convention 只包含检查范围，不包含设计目的。
func (s SpecDocument) Convention() string {
	var out strings.Builder
	out.WriteString(cleanText(s.Spec))
	if len(s.Additional) != 0 {
		out.WriteString("\n\n" + additionalHeading + "\n")
		for _, item := range s.Additional {
			out.WriteString("\n- ")
			out.WriteString(strings.ReplaceAll(cleanText(item), "\n", "\n  "))
		}
	}
	return out.String()
}

// Markdown 生成规则包的 spec.md，设计目的为空时省略该段。
func (s SpecDocument) Markdown() string {
	prefix := ""
	if p := cleanText(s.Purpose); p != "" {
		prefix = purposeHeading + "\n\n" + p + "\n\n"
	}
	return prefix + specHeading + "\n\n" + s.Convention() + "\n"
}

// ParseSpec 只识别约定的三个标题，不把无标题的旧文件当作规范。
func ParseSpec(text string) (SpecDocument, error) {
	var doc SpecDocument
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	// 只在行首切分二级标题，保留正文中的空行和列表续行缩进。
	section := func(heading string) string {
		if len(lines) == 0 || lines[0] != heading {
			return ""
		}
		lines = lines[1:]
		n := 0
		for n < len(lines) && !strings.HasPrefix(lines[n], "## ") {
			n++
		}
		body := strings.Join(lines[:n], "\n")
		lines = lines[n:]
		if ValidateSpecText(body) != nil {
			return ""
		}
		return strings.TrimSpace(body)
	}
	if lines[0] == purposeHeading {
		doc.Purpose = section(purposeHeading)
		if doc.Purpose == "" {
			return SpecDocument{}, i18n.NewError("bundle.invalid_spec")
		}
	}
	doc.Spec = section(specHeading)
	if doc.Spec == "" {
		return SpecDocument{}, i18n.NewError("bundle.invalid_spec")
	}
	if len(lines) == 0 {
		return doc, nil
	}
	if lines[0] != additionalHeading {
		return SpecDocument{}, i18n.NewError("bundle.invalid_spec")
	}
	items, err := parseAdditional(lines[1:])
	if err != nil {
		return SpecDocument{}, err
	}
	doc.Additional = items
	return doc, nil
}

func parseAdditional(lines []string) ([]string, error) {
	var items []string
	for len(lines) > 0 {
		line := lines[0]
		lines = lines[1:]
		if strings.TrimSpace(line) == "" {
			continue
		}
		first, ok := strings.CutPrefix(line, "- ")
		if !ok || strings.TrimSpace(first) == "" {
			return nil, i18n.NewError("bundle.invalid_additional")
		}
		// 条目内的空行也要缩进；未缩进的空行只能分隔条目。
		var item strings.Builder
		item.WriteString(first)
		for len(lines) > 0 && strings.HasPrefix(lines[0], "  ") {
			item.WriteByte('\n')
			item.WriteString(lines[0][2:])
			lines = lines[1:]
		}
		if err := ValidateSpecText(item.String()); err != nil {
			return nil, err
		}
		items = append(items, strings.TrimSpace(item.String()))
	}
	if len(items) == 0 {
		return nil, i18n.NewError("bundle.invalid_additional")
	}
	return items, nil
}
