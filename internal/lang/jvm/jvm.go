// Package jvm 提供 Java 和 Kotlin 插件，用 ast-grep 自带的解析器检查片段。
package jvm

import (
	_ "embed"
	"regexp"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

//go:embed java.md
var javaHints string

//go:embed kotlin.md
var kotlinHints string

// Dump 返回 ast-grep 的 CST，包括匿名标点和缺失节点。
type Dump func(langID, src string) (string, error)

// Language 共享解析逻辑，只按语言区分顶层声明和片段的外围结构。
type Language struct {
	id    string
	exts  []string
	hints string
	dump  Dump
}

// NewJava 创建 Java 插件。
func NewJava(dump Dump) Language {
	return Language{"java", []string{".java"}, javaHints, dump}
}

// NewKotlin 创建 Kotlin 插件，验证用例默认写为 .kt。
func NewKotlin(dump Dump) Language {
	return Language{"kotlin", []string{".kt", ".kts"}, kotlinHints, dump}
}

// ID 返回 ast-grep 的语言标识。
func (l Language) ID() string { return l.id }

// Extensions 返回文件补全使用的扩展名。
func (l Language) Extensions() []string { return l.exts }

// PromptHints 返回规则生成和修复需要的节点说明。
func (l Language) PromptHints() string { return l.hints }

// ast-grep 把语法错误也导出为树；缺失的匿名标点只有 CST 里看得到。
var parseError = regexp.MustCompile(`(?m)^ *(?:\w+: )?(?:ERROR|MISSING) .*`)

// Java 在类外会把字段解析为局部变量。检查其 modifiers 下只能用于成员的关键字。
var memberModifier = regexp.MustCompile(`(?m)^      (?:private|protected|public|static|volatile|transient) `)

func (l Language) parse(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.NewError("lang.empty_snippet")
	}
	tree, err := l.dump(l.id, src)
	if err != nil {
		return "", err
	}
	if problem := parseError.FindString(tree); problem != "" {
		return "", i18n.NewError("lang.syntax_error", i18n.Data{"Language": l.id, "Detail": strings.TrimSpace(problem)})
	}
	return tree, nil
}

// Check 检查解析器是否报告语法错误，不进行类型检查。
func (l Language) Check(src string) error {
	_, err := l.parse(src)
	return err
}

// Normalize 保留完整文件，按语法树的直接子节点识别独立方法和可执行语句。
func (l Language) Normalize(snippet string) (string, error) {
	src := strings.TrimSpace(strings.ReplaceAll(snippet, "\r\n", "\n")) + "\n"
	tree, err := l.parse(src)
	if err != nil {
		return "", err
	}
	wrapped := l.wrap(src, tree)
	if wrapped != src {
		if err := l.Check(wrapped); err != nil {
			return "", i18n.Wrap(err, "lang.parse_completed")
		}
	}
	return wrapped, nil
}

func (l Language) wrap(src, tree string) string {
	// 调试树每层缩进两个空格。只看根节点下一层，避免把类内的方法再次包装。
	for line := range strings.SplitSeq(tree, "\n") {
		child, ok := strings.CutPrefix(line, "  ")
		if !ok || strings.HasPrefix(child, " ") {
			continue
		}
		kind, _, _ := strings.Cut(child, " ")
		if kind == "local_variable_declaration" && memberModifier.MatchString(tree) {
			kind = "field_declaration"
		}
		switch kind {
		case "line_comment", "block_comment", "multiline_comment":
			continue
		case "package_declaration", "import_declaration", "module_declaration",
			"class_declaration", "interface_declaration", "enum_declaration",
			"record_declaration", "annotation_type_declaration",
			"package_header", "import_list", "file_annotation", "shebang_line":
			return src
		case "method_declaration", "field_declaration", "constructor_declaration":
			return "class Example {\n" + src + "}\n"
		case "function_declaration", "object_declaration", "property_declaration", "type_alias":
			continue
		default:
			if l.id == "java" {
				return "class Example {\nvoid example() {\n" + src + "}\n}\n"
			}
			return "fun example() {\n" + src + "}\n"
		}
	}
	return src
}
