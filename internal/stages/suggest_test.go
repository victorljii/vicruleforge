package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/lang/jvm"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const suggestOut = `{"cases":[` +
	`{"title":"range 循环里打印","code":"for _, it := range items {\n\tfmt.Println(it)\n}"},` +
	`{"title":"语法错误","code":"func f( {"},` +
	`{"title":"无参数","code":"fmt.Println()"}]}`

func TestSuggest(t *testing.T) {
	sc := llm.NewScripted().Add("suggest", suggestOut)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	got, warnings, err := stages.Suggest(context.Background(), d, stages.SuggestInput{
		Spec:     "禁止 fmt.Println",
		Expect:   stages.ExpectInvalid,
		Existing: []stages.Example{{Expect: stages.ExpectInvalid, Code: "fmt.Println(\"sum\", a+b)\n"}},
		Hint:     "多来几个嵌套在 if 里的",
		Count:    3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Title != "range 循环里打印" || got[1].Code != "fmt.Println()\n" {
		t.Fatalf("got %+v", got)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "语法错误") {
		t.Fatalf("warnings = %v", warnings)
	}
	prompt := sc.Requests[0].Messages[0].Content
	for _, want := range []string{"Write 3 violating go", "禁止 fmt.Println", `fmt.Println("sum", a+b)`, "多来几个嵌套在 if 里的"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q：\n%s", want, prompt)
		}
	}
	if sc.Requests[0].SchemaName != "suggest" {
		t.Fatalf("schema = %q", sc.Requests[0].SchemaName)
	}
}

func TestSuggestJava(t *testing.T) {
	ag := astgreptest.Runner(t)
	java := jvm.NewJava(func(id, src string) (string, error) { return ag.DumpCST(t.Context(), id, src) })
	sc := llm.NewScripted().Add("suggest", `{"cases":[{"title":"打印","code":"System.out.println(x);"},{"title":"残缺","code":"class Demo {"}]}`)
	got, warnings, err := stages.Suggest(t.Context(), &stages.Deps{LLM: sc, Lang: java},
		stages.SuggestInput{Spec: "禁止打印", Expect: stages.ExpectInvalid, Count: 2})
	if err != nil || len(got) != 1 || got[0].Code != "System.out.println(x);\n" || len(warnings) != 1 {
		t.Fatalf("got %+v, warnings %v, err %v", got, warnings, err)
	}
	prompt := sc.Requests[0].Messages[0].Content
	if !strings.Contains(prompt, "violating java") || strings.Contains(prompt, "package clause") {
		t.Fatalf("Java 提示不应要求补 Go 的包声明：%s", prompt)
	}
}

func TestSuggestValidAsksForNearMisses(t *testing.T) {
	sc := llm.NewScripted().Add("suggest", `{"cases":[{"title":"Printf","code":"fmt.Printf(\"%d\", 1)"}]}`)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	got, _, err := stages.Suggest(context.Background(), d, stages.SuggestInput{
		Spec: "禁止 fmt.Println", Expect: stages.ExpectValid, Count: 4,
	})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, err %v", got, err)
	}
	prompt := sc.Requests[0].Messages[0].Content
	if !strings.Contains(prompt, "compliant") || !strings.Contains(prompt, "near misses") {
		t.Fatalf("prompt：\n%s", prompt)
	}
}

func TestSuggestRejectsEmptyOutput(t *testing.T) {
	sc := llm.NewScripted().Add("suggest", `{"cases":[]}`, `{"cases":[]}`)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	_, _, err := stages.Suggest(context.Background(), d, stages.SuggestInput{
		Spec: "x", Expect: stages.ExpectInvalid, Count: 4,
	})
	if err == nil || len(sc.Requests) != 2 {
		t.Fatalf("err = %v, requests = %d", err, len(sc.Requests))
	}
}
