package wizard_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

func TestAISuggestionsInCaseStep(t *testing.T) {
	e := newEnv(t,
		step{title: "设计目的", reply: "统一日志入口"},
		step{title: "第 1 条违规用例", reply: "?ai"},
		step{title: "怎么处理这条用例", reply: "keep"},
		step{title: "怎么处理这条用例", reply: "edit"},
		step{title: "修改这条用例", reply: "func f( {"},
		step{title: "修改这条用例", reply: "if ok {\n\tfmt.Println(2)\n}"},
		step{title: "怎么处理这条用例", reply: "drop"},
		step{title: "保留了 2 条", reply: "more"},
		step{title: "对下一批有什么要求", reply: "多来几个嵌套在 if 里的"},
		step{title: "怎么处理这条用例", reply: "drop_rest"},
		step{title: "保留了 0 条", reply: "done"},
		step{title: "第 3 条违规用例", reply: ""},
		step{title: "第 1 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "quit"},
	)
	e.suggest.batches = [][]wizard.Suggestion{
		{
			{Title: "range 循环", Code: "for _, it := range items {\n\tfmt.Println(it)\n}\n"},
			{Title: "if 里", Code: "if ok {\n\tfmt.Println(1)\n}\n"},
			{Title: "无参数", Code: "fmt.Println()\n"},
		},
		{
			{Title: "嵌套 if", Code: "if a {\n\tif b {\n\t\tfmt.Println()\n\t}\n}\n"},
			{Title: "另一个", Code: "fmt.Println(3)\n"},
		},
	}
	err := e.run(t, "ai1", wizard.Seed{Spec: "禁止 fmt.Println"})
	if !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	if len(e.ask.rejected) != 1 {
		t.Fatalf("修改时的语法错误应当被拒一次：%q", e.ask.rejected)
	}
	got, err := e.store.Load("ai1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cases) != 2 || got.Cases[0].Source != draft.SourceAI || got.Cases[1].Source != draft.SourceAI ||
		got.Cases[1].Code != "if ok {\n\tfmt.Println(2)\n}\n" {
		t.Fatalf("cases = %+v", got.Cases)
	}
	if len(e.suggest.reqs) != 2 {
		t.Fatalf("应当请求两批，实际 %d", len(e.suggest.reqs))
	}
	first, second := e.suggest.reqs[0], e.suggest.reqs[1]
	if first.Purpose != "统一日志入口" || second.Purpose != first.Purpose || second.Spec != first.Spec {
		t.Fatalf("两批建议应使用相同的独立设计目的和规范：%+v", e.suggest.reqs)
	}
	if first.Spec != "禁止 fmt.Println" || first.Expect != draft.ExpectInvalid || len(first.Existing) != 0 || first.Hint != "" {
		t.Fatalf("first = %+v", first)
	}
	if second.Hint != "多来几个嵌套在 if 里的" || len(second.Existing) != 2 {
		t.Fatalf("second = %+v", second)
	}
	if !strings.Contains(e.out.String(), "AI 建议的违规用例 1/3：range 循环") {
		t.Fatalf("输出：\n%s", e.out.String())
	}
}

func TestAISuggestFailureReturnsToInput(t *testing.T) {
	e := newEnv(t,
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", reply: "?ai"},
		step{title: "第 1 条违规用例", reply: "fmt.Println(1)"},
		step{title: "第 2 条违规用例", reply: ""},
		step{title: "第 1 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "quit"},
	)
	e.suggest.errs = []error{errors.New("网络错误")}
	if err := e.run(t, "ai2", wizard.Seed{Spec: "禁止 fmt.Println"}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(e.out.String(), "AI 生成失败：网络错误") {
		t.Fatalf("输出：\n%s", e.out.String())
	}
}

func TestAISuggestFromReviewMenu(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "下一步做什么", reply: "ai_good"},
		step{title: "怎么处理这条用例", reply: "keep"},
		step{title: "保留了 1 条", reply: "done"},
		step{title: "下一步做什么", reply: "quit"},
	)
	e.suggest.batches = [][]wizard.Suggestion{{{Title: "Printf", Code: "fmt.Printf(\"%d\", 1)\n"}}}
	d := readyDraft("ai3")
	d.Purpose = "统一日志入口"
	d.AppendSpec("测试除外")
	d.AppendSpec("包含循环\n也包含嵌套")
	saveDraft(t, e.store, d)
	if err := e.run(t, "ai3", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	req := e.suggest.reqs[0]
	if req.Expect != draft.ExpectValid || len(req.Existing) != 1 || req.Purpose != d.Purpose ||
		req.Spec != "禁止 fmt.Println\n\n## Additional specification\n\n- 测试除外\n- 包含循环\n  也包含嵌套" {
		t.Fatalf("req = %+v", req)
	}
	got, _ := e.store.Load("ai3")
	if got.Count(draft.ExpectValid) != 1 {
		t.Fatalf("cases = %+v", got.Cases)
	}
}

func TestAICommandRejectedWithoutSuggester(t *testing.T) {
	e := newEnv(t,
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", reply: "?ai"},
		step{title: "第 1 条违规用例", err: errors.New("stop")},
	)
	e.w.Suggest = nil
	_ = e.run(t, "ai4", wizard.Seed{Spec: "禁止 fmt.Println"})
	if len(e.ask.rejected) != 1 || !strings.Contains(e.ask.rejected[0], "没有配置") {
		t.Fatalf("rejected = %q", e.ask.rejected)
	}
}
