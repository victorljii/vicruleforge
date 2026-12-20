package bundle

import (
	"reflect"
	"strings"
	"testing"
)

func TestSpecDocumentRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		doc  SpecDocument
		want string
	}{
		{SpecDocument{Spec: "what"}, "## Specification\n\nwhat\n"},
		{SpecDocument{Purpose: "why\n原因", Spec: "what"}, "## Purpose\n\nwhy\n原因\n\n## Specification\n\nwhat\n"},
		{SpecDocument{Spec: "what", Additional: []string{"one"}}, "## Specification\n\nwhat\n\n## Additional specification\n\n- one\n"},
		{SpecDocument{Purpose: "why", Spec: "what", Additional: []string{"one\nmore\n\n- nested", "two"}},
			"## Purpose\n\nwhy\n\n## Specification\n\nwhat\n\n## Additional specification\n\n- one\n  more\n  \n  - nested\n- two\n"},
	} {
		if got := tc.doc.Markdown(); got != tc.want {
			t.Errorf("Markdown = %q, want %q", got, tc.want)
		}
		for _, text := range []string{tc.want, strings.ReplaceAll(tc.want, "\n", "\r\n")} {
			got, err := ParseSpec(text)
			if err != nil || !reflect.DeepEqual(got, tc.doc) {
				t.Errorf("ParseSpec(%q) = %+v, %v", text, got, err)
			}
		}
	}
}

func TestAdditionalLineBoundaries(t *testing.T) {
	const header = "## Specification\n\nwhat\n\n## Additional specification\n\n"
	for _, text := range []string{"- 第一段\n\n  第二段", "- 第一段\n \n  第二段", "- 第一段\n  ## \n"} {
		if _, err := ParseSpec(header + text); err == nil {
			t.Errorf("应拒绝非法续行：%q", text)
		}
	}
	doc, err := ParseSpec(header + "- 第一段\n  \n  第二段\n\n- 另一条\n")
	if err != nil || !reflect.DeepEqual(doc.Additional, []string{"第一段\n\n第二段", "另一条"}) {
		t.Fatalf("应保留条目内缩进的空行：%q, %v", doc.Additional, err)
	}
}

func TestValidateSpecText(t *testing.T) {
	for _, text := range []string{"## Notes", "  ## Purpose", "why\r\n## Specification\nwhat", "正文\n## ", "  ## \r\n"} {
		if ValidateSpecText(text) == nil {
			t.Errorf("应拒绝嵌入的标题：%q", text)
		}
	}
	if err := ValidateSpecText("说明 ## 字符\n### 示例"); err != nil {
		t.Fatal(err)
	}
}
