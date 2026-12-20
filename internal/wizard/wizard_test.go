package wizard_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/lang/jvm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

// step 是一次提问的预期和回答：title 是提问标题应当包含的文字。
type step struct {
	title string
	reply string
	label string
	err   error
}

type fakeAsk struct {
	t        *testing.T
	locale   i18n.Locale
	script   []step
	i        int
	rejected []string
}

func (f *fakeAsk) next(title string) step {
	f.t.Helper()
	if f.i >= len(f.script) {
		f.t.Fatalf("脚本已用完，意外的提问：%q", title)
	}
	s := f.script[f.i]
	f.i++
	if !strings.Contains(title, s.title) {
		f.t.Fatalf("第 %d 个提问应当包含 %q，实际是 %q", f.i, s.title, title)
	}
	return s
}

func (f *fakeAsk) Text(spec ask.Text) (string, error) {
	f.t.Helper()
	for {
		s := f.next(spec.Title)
		if s.err != nil {
			return "", s.err
		}
		if spec.Validate != nil {
			if err := spec.Validate(s.reply); err != nil {
				f.rejected = append(f.rejected, f.locale.Error(err))
				continue
			}
		}
		return s.reply, nil
	}
}

func (f *fakeAsk) Choose(title string, choices []ask.Choice) (string, error) {
	f.t.Helper()
	s := f.next(title)
	if s.err != nil {
		return "", s.err
	}
	for _, c := range choices {
		if c.Key == s.reply {
			if s.label != "" && c.Label != s.label {
				f.t.Fatalf("key %q: expected %q, got %q", c.Key, s.label, c.Label)
			}
			return s.reply, nil
		}
	}
	f.t.Fatalf("提问 %q 没有选项 %q", title, s.reply)
	return "", nil
}

func (f *fakeAsk) done() {
	f.t.Helper()
	if f.i != len(f.script) {
		f.t.Fatalf("脚本还剩 %d 步没有用到", len(f.script)-f.i)
	}
}

type fakeGen struct {
	outcomes []error
	calls    []draft.Draft
}

func (g *fakeGen) generate(_ context.Context, l lang.Language, d draft.Draft) (*draft.Result, error) {
	if l.ID() != d.Language {
		return nil, errors.New("生成语言与草稿不一致")
	}
	i := len(g.calls)
	g.calls = append(g.calls, d)
	if i < len(g.outcomes) && g.outcomes[i] != nil {
		return nil, g.outcomes[i]
	}
	return sampleResult(d.ID, "new"), nil
}

func sampleResult(id, message string) *draft.Result {
	return &draft.Result{
		RuleYAML:  "id: " + id + "\nlanguage: go\nseverity: warning\nmessage: " + message + "\nrule:\n  pattern: x()\n",
		TestsYAML: "id: " + id + "\nvalid: []\ninvalid: ['package p; func f(){ x() }']\n",
	}
}

type fakeSuggest struct {
	batches  [][]wizard.Suggestion
	errs     []error
	reqs     []wizard.SuggestRequest
	language string
}

func (s *fakeSuggest) suggest(_ context.Context, l lang.Language, req wizard.SuggestRequest) ([]wizard.Suggestion, error) {
	s.language = l.ID()
	i := len(s.reqs)
	req.Existing = append([]draft.Case(nil), req.Existing...)
	s.reqs = append(s.reqs, req)
	if i < len(s.errs) && s.errs[i] != nil {
		return nil, s.errs[i]
	}
	if i < len(s.batches) {
		return s.batches[i], nil
	}
	return nil, nil
}

type env struct {
	w       *wizard.Wizard
	ask     *fakeAsk
	gen     *fakeGen
	suggest *fakeSuggest
	out     *bytes.Buffer
	store   draft.Store
	cwd     string
}

func newEnv(t *testing.T, script ...step) *env {
	t.Helper()
	e := defaultEnv(t, script...)
	zh, ok := i18n.Match("zh-CN")
	if !ok {
		t.Fatal("缺少中文翻译")
	}
	e.w.Locale, e.ask.locale = zh, zh
	return e
}

func defaultEnv(t *testing.T, script ...step) *env {
	t.Helper()
	cwd := t.TempDir()
	bad := "package p\n\nimport \"fmt\"\n\nfunc f() {\n\tfmt.Println(1)\n}\n"
	if err := os.WriteFile(filepath.Join(cwd, "bad.go"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	e := &env{
		ask:     &fakeAsk{t: t, script: script},
		gen:     &fakeGen{},
		suggest: &fakeSuggest{},
		out:     &bytes.Buffer{},
		store:   draft.Store{Dir: t.TempDir()},
		cwd:     cwd,
	}
	e.w = &wizard.Wizard{
		Ask: e.ask, Store: e.store, Languages: lang.NewRegistry(golang.New()), Generate: e.gen.generate,
		Suggest: e.suggest.suggest, Out: e.out, Cwd: cwd, BundlesDir: filepath.Join(cwd, "bundles"),
	}
	return e
}

func (e *env) run(t *testing.T, id string, seed wizard.Seed) error {
	t.Helper()
	err := e.w.Run(context.Background(), id, seed)
	e.ask.done()
	return err
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDefaultEnglishWizard(t *testing.T) {
	t.Parallel()
	e := defaultEnv(t,
		step{title: "What should this rule check?", reply: "禁止 fmt.Println"},
		step{title: "Purpose", reply: ""},
		step{title: "Invalid case #1", reply: ""},
		step{title: "Invalid case #1", reply: "fmt.Println(1)"},
		step{title: "Invalid case #2", reply: ""},
		step{title: "Valid case #1", reply: "?ai"},
		step{title: "What should we do with this case?", reply: "keep"},
		step{title: "Kept 1 case", reply: "done"},
		step{title: "Valid case #2", reply: ""},
		step{title: "What's next?", reply: "generate", label: "Generate the rule"},
		step{title: "repair hint", reply: "检查内层 has"},
	)
	e.suggest.batches = [][]wizard.Suggestion{{{Title: "保留原文", Code: "log.Println(1)\n"}}}
	e.w.Generate = func(ctx context.Context, l lang.Language, d draft.Draft) (*draft.Result, error) {
		hint, err := e.w.AskRepairHint()
		if err != nil || hint != "检查内层 has" {
			t.Fatalf("hint=%q err=%v", hint, err)
		}
		return nil, ask.ErrCanceled
	}
	if err := e.run(t, "no-print", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	if len(e.ask.rejected) != 1 || !strings.Contains(e.ask.rejected[0], "At least one invalid case") {
		t.Fatalf("validation: %q", e.ask.rejected)
	}
	for _, want := range []string{"Added invalid case #1: pasted, 1 line\n", "保留原文", "Spec: 禁止 fmt.Println", "Purpose: (not set)", "Draft saved", "vicruleforge new no-print"} {
		if !strings.Contains(e.out.String(), want) {
			t.Errorf("missing %q in %s", want, e.out)
		}
	}
	if d, err := e.store.Load("no-print"); err != nil || d.Spec != "禁止 fmt.Println" || len(d.Cases) != 2 {
		t.Fatalf("draft=%+v err=%v", d, err)
	}
}

func TestEnglishResumeAndSave(t *testing.T) {
	e := defaultEnv(t,
		step{title: "this draft?", reply: "overwrite", label: "Overwrite the existing draft and start over"},
		step{title: "Overwrite draft example", reply: "cancel", label: "Cancel and go back"},
		step{title: "this draft?", reply: "continue", label: "Resume this draft"},
		step{title: "passed all tests", reply: "save", label: "Save the rule bundle (rule.yml, test.yml, spec.md)"},
		step{title: "Save an extra copy", reply: "none", label: "No"},
	)
	d := readyDraft("example")
	d.Result = sampleResult(d.ID, "原有提示")
	saveDraft(t, e.store, d)
	if err := e.run(t, d.ID, wizard.Seed{}); err != nil {
		t.Fatal(err)
	}
	if len(e.gen.calls) != 0 || !strings.Contains(e.out.String(), "Saved rule bundle:") ||
		readFile(t, filepath.Join(e.w.BundlesDir, d.ID, "rule.yml")) != d.Result.RuleYAML {
		t.Fatalf("expected unchanged cached result, got %s", e.out)
	}
}

func TestResumeChineseFromContext(t *testing.T) {
	t.Parallel()
	e := defaultEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue", label: "继续这份草稿"},
		step{title: "下一步做什么", reply: "quit", label: "退出（保留草稿）"},
	)
	d := readyDraft("no-print")
	d.Spec = "Avoid fmt.Println"
	saveDraft(t, e.store, d)
	before := readFile(t, e.store.Path(d.ID))
	zh, _ := i18n.Match("zh-CN")
	err := e.w.Run(i18n.With(t.Context(), zh), d.ID, wizard.Seed{})
	e.ask.done()
	if !errors.Is(err, wizard.ErrAborted) || !strings.Contains(zh.Error(err), "已中止") {
		t.Fatalf("err=%v", err)
	}
	if !strings.Contains(e.out.String(), "规范：Avoid fmt.Println") || readFile(t, e.store.Path(d.ID)) != before {
		t.Fatalf("恢复草稿时应保留原文和文件：%s", e.out)
	}
}

func TestNewDraftFullFlow(t *testing.T) {
	e := newEnv(t,
		step{title: "要检查什么", reply: "禁止 fmt.Println"},
		step{title: "设计目的", reply: " 统一日志入口\n避免遗漏上下文 "},
		step{title: "第 1 条违规用例", reply: ""},
		step{title: "第 1 条违规用例", reply: "@missing.go"},
		step{title: "第 1 条违规用例", reply: "@bad.go#6"},
		step{title: "第 2 条违规用例", reply: ""},
		step{title: "第 1 条合规用例", reply: "log.Println(1)"},
		step{title: "第 2 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "save"},
		step{title: "额外保存", reply: "other"},
		step{title: "保存到哪个目录", reply: "out"},
	)
	if err := e.run(t, "no-fmt-println", wizard.Seed{Severity: "error"}); err != nil {
		t.Fatalf("%v\n%s", err, e.out.String())
	}
	if len(e.ask.rejected) != 2 || !strings.Contains(e.ask.rejected[0], "至少需要一条") ||
		!strings.Contains(e.ask.rejected[1], "不存在") {
		t.Fatalf("rejected = %q", e.ask.rejected)
	}
	if len(e.gen.calls) != 1 {
		t.Fatalf("应当生成一次，实际 %d 次", len(e.gen.calls))
	}
	checkNewDraft(t, e.gen.calls[0])
	const wantDoc = "## Purpose\n\n统一日志入口\n避免遗漏上下文\n\n## Specification\n\n禁止 fmt.Println\n"
	for _, name := range []string{"rule.yml", "test.yml", "spec.md"} {
		a := readFile(t, filepath.Join(e.cwd, "bundles", "no-fmt-println", name))
		b := readFile(t, filepath.Join(e.cwd, "out", "no-fmt-println", name))
		if a != b || name == "spec.md" && a != wantDoc {
			t.Fatalf("两份规则包或规范内容不一致：%s", name)
		}
	}
	if e.store.Exists("no-fmt-println") {
		t.Fatal("保存后应当删除草稿")
	}
	for _, want := range []string{"设计目的：统一日志入口 …", "# spec.md\n" + wantDoc, "已添加违规用例 #1：bad.go#6，1 行", "已保存规则包", "额外副本"} {
		if !strings.Contains(e.out.String(), want) {
			t.Errorf("输出缺少 %q：\n%s", want, e.out.String())
		}
	}
}

func checkNewDraft(t *testing.T, d draft.Draft) {
	t.Helper()
	if d.Spec != "禁止 fmt.Println" || !d.PurposeConfirmed || d.Purpose != "统一日志入口\n避免遗漏上下文" ||
		d.Severity != "error" || len(d.Cases) != 2 ||
		d.Cases[0].Source != "bad.go#6" || d.Cases[0].Code != "\tfmt.Println(1)\n" ||
		d.Cases[1].Source != draft.SourcePaste || d.Cases[1].Expect != draft.ExpectValid {
		t.Fatalf("draft = %+v", d)
	}
}

func saveDraft(t *testing.T, s draft.Store, d *draft.Draft) {
	t.Helper()
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
}

func readyDraft(id string) *draft.Draft {
	return &draft.Draft{
		ID: id, Spec: "禁止 fmt.Println", PurposeConfirmed: true, CasesConfirmed: true,
		Cases: []draft.Case{{Expect: draft.ExpectInvalid, Source: draft.SourcePaste, Code: "fmt.Println(1)\n"}},
	}
}

func TestResumeSkipsCompletedSteps(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "save"},
		step{title: "额外保存", reply: "none"},
	)
	saveDraft(t, e.store, readyDraft("r1"))
	if err := e.run(t, "r1", wizard.Seed{PurposeSet: true, Purpose: "被忽略"}); err != nil {
		t.Fatal(err)
	}
	if e.gen.calls[0].Spec != "禁止 fmt.Println" || e.gen.calls[0].Purpose != "" || e.gen.calls[0].Language != "go" {
		t.Fatalf("spec = %q", e.gen.calls[0].Spec)
	}
	if !strings.Contains(e.out.String(), "已忽略") || !strings.Contains(e.out.String(), "--purpose") {
		t.Fatalf("应当提示命令行参数被忽略：\n%s", e.out.String())
	}
	if got := readFile(t, filepath.Join(e.cwd, "bundles", "r1", "spec.md")); got != "## Specification\n\n禁止 fmt.Println\n" {
		t.Fatalf("空设计目的不应生成标题：%q", got)
	}
}

func TestResumeKotlinDraft(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", reply: "for (x in xs) { println(x) }"},
		step{title: "第 2 条违规用例", reply: ""},
		step{title: "第 1 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "quit"},
	)
	ag := astgreptest.Runner(t)
	kotlin := jvm.NewKotlin(func(id, code string) (string, error) { return ag.DumpCST(t.Context(), id, code) })
	e.w.Languages = lang.NewRegistry(golang.New(), kotlin)
	saveDraft(t, e.store, &draft.Draft{ID: "kt", Language: "kotlin", Spec: "循环内禁止打印"})
	if err := e.run(t, "kt", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	if e.gen.calls[0].Language != "kotlin" || !strings.Contains(e.out.String(), "kotlin") {
		t.Fatalf("未恢复 Kotlin：%s", e.out)
	}
}

func TestAnnotatedCasesAndAIEdit(t *testing.T) {
	ag := astgreptest.Runner(t)
	dump := func(id, code string) (string, error) { return ag.DumpCST(t.Context(), id, code) }
	for _, tt := range []struct {
		l         lang.Language
		bad, good string
	}{
		{jvm.NewJava(dump), "@Override\npublic void run() { log(); }", "@Test void run() { work(); }"},
		{jvm.NewKotlin(dump), "@Test\nfun run() { log() }", "@Test fun run() { work() }"},
		{jvm.NewKotlin(dump), "@file:[JvmName(\"Demo\") JvmMultifileClass]\npackage demo\nfun main() = log()", "fun run() = work()"},
	} {
		t.Run(tt.l.ID(), func(t *testing.T) {
			e := newEnv(t,
				step{title: "设计目的", reply: ""},
				step{title: "第 1 条违规用例", reply: tt.bad},
				step{title: "第 2 条违规用例", reply: ""},
				step{title: "第 1 条合规用例", reply: "?ai"},
				step{title: "怎么处理这条用例", reply: "edit"},
				step{title: "修改这条用例", reply: tt.good},
				step{title: "保留了 1 条", reply: "done"},
				step{title: "第 2 条合规用例", reply: ""},
				step{title: "下一步做什么", reply: "quit"},
			)
			e.w.Languages = lang.NewRegistry(tt.l)
			e.suggest.batches = [][]wizard.Suggestion{{{Title: "允许", Code: tt.good}}}
			if err := e.run(t, "log", wizard.Seed{Spec: "禁止 log", Language: tt.l.ID()}); !errors.Is(err, wizard.ErrAborted) {
				t.Fatal(err)
			}
			d, err := e.store.Load("log")
			if err != nil || e.suggest.language != tt.l.ID() || len(d.Cases) != 2 ||
				d.Cases[0].Source != draft.SourcePaste || d.Cases[1].Source != draft.SourceAI {
				t.Fatalf("草稿：%+v, %v", d, err)
			}
		})
	}
}

func TestLanguageConflictKeepsOldDraft(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "rename"},
		step{title: "新的规则名", reply: "fresh"},
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	e.w.Languages = lang.NewRegistry(golang.New(), jvm.NewJava(nil))
	saveDraft(t, e.store, readyDraft("old"))
	err := e.run(t, "old", wizard.Seed{Spec: "Java 规范", Language: "java"})
	if !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	fresh, err := e.store.Load("fresh")
	if err != nil || fresh.Language != "java" {
		t.Fatalf("新草稿：%+v, %v", fresh, err)
	}
	old, err := e.store.Load("old")
	if err != nil || old.Spec != "禁止 fmt.Println" || !strings.Contains(e.out.String(), "--lang") {
		t.Fatalf("旧草稿：%+v, %v, %s", old, err, e.out)
	}
}

func TestOverwriteDraftCanceledKeepsOriginal(t *testing.T) {
	for _, tt := range []struct {
		name  string
		steps []step
	}{
		{"返回菜单", []step{
			{title: "确认覆盖", reply: "cancel"},
			{title: "怎么处理这份草稿", reply: "cancel"},
		}},
		{"中止确认", []step{{title: "确认覆盖", err: ask.ErrCanceled}}},
		{"未提交新规范", []step{
			{title: "确认覆盖", reply: "overwrite"},
			{title: "要检查什么", reply: "  "},
			{title: "要检查什么", reply: "新规范\n## Purpose"},
			{title: "要检查什么", err: ask.ErrCanceled},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, append([]step{{title: "怎么处理这份草稿", reply: "overwrite"}}, tt.steps...)...)
			e.w.Languages = lang.NewRegistry(golang.New(), jvm.NewJava(nil))
			saveDraft(t, e.store, readyDraft("dao"))
			before := readFile(t, e.store.Path("dao"))
			if err := e.run(t, "dao", wizard.Seed{Language: "java"}); !errors.Is(err, wizard.ErrAborted) {
				t.Fatal(err)
			}
			if readFile(t, e.store.Path("dao")) != before {
				t.Fatal("提交新规范前不应改动原稿")
			}
		})
	}
}

func TestOverwriteDraftAfterSpec(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "overwrite"},
		step{title: "确认覆盖", reply: "overwrite"},
		step{title: "要检查什么", reply: "禁止循环调用 DAO"},
		step{title: "设计目的", err: ask.ErrCanceled},
	)
	e.w.Languages = lang.NewRegistry(golang.New(), jvm.NewJava(nil))
	d := readyDraft("dao")
	d.Purpose, d.Severity, d.Result = "旧目的", "warning", &draft.Result{RuleYAML: "old"}
	saveDraft(t, e.store, d)
	if err := e.run(t, d.ID, wizard.Seed{Language: "java"}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	got, err := e.store.Load(d.ID)
	if err != nil || got.Language != "java" || got.Spec != "禁止循环调用 DAO" || got.Severity != "" ||
		got.Purpose != "" || got.PurposeConfirmed || len(got.Cases) != 0 || got.CasesConfirmed || got.Result != nil {
		t.Fatalf("应为全新的 Java 草稿：%+v, %v", got, err)
	}
}

func TestOverwriteDraftUsesSeed(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "overwrite"},
		step{title: "确认覆盖", reply: "overwrite"},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	saveDraft(t, e.store, readyDraft("same"))
	seed := wizard.Seed{Spec: "新规范", Purpose: " 新目的 ", PurposeSet: true, Severity: "error", Good: []draft.Case{{Expect: draft.ExpectValid, Code: "ok()"}}}
	if err := e.run(t, "same", seed); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	got, err := e.store.Load("same")
	if err != nil || got.Language != "go" || got.Spec != seed.Spec || got.Severity != seed.Severity ||
		got.Purpose != "新目的" || !got.PurposeConfirmed || len(got.Cases) != 1 || got.Cases[0] != seed.Good[0] || got.CasesConfirmed {
		t.Fatalf("应只使用本次参数：%+v, %v", got, err)
	}
}

func TestResumeAsksMissingGoodCases(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "第 1 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "quit"},
	)
	d := readyDraft("r2")
	d.CasesConfirmed = false
	saveDraft(t, e.store, d)
	if err := e.run(t, "r2", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	got, err := e.store.Load("r2")
	if err != nil || !got.CasesConfirmed {
		t.Fatalf("got = %+v, err = %v", got, err)
	}
}

func TestRenameOnExistingDraft(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "rename"},
		step{title: "新的规则名", reply: "Bad Name"},
		step{title: "新的规则名", reply: "taken"},
		step{title: "新的规则名", reply: "fresh"},
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	saveDraft(t, e.store, readyDraft("old"))
	saveDraft(t, e.store, readyDraft("taken"))
	err := e.run(t, "old", wizard.Seed{Spec: "新规范"})
	if !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	if len(e.ask.rejected) != 2 {
		t.Fatalf("rejected = %q", e.ask.rejected)
	}
	fresh, err := e.store.Load("fresh")
	if err != nil || fresh.Spec != "新规范" {
		t.Fatalf("fresh = %+v, err = %v", fresh, err)
	}
	old, err := e.store.Load("old")
	if err != nil || old.Spec != "禁止 fmt.Println" {
		t.Fatalf("旧草稿不应被改动：%+v, %v", old, err)
	}
	if !strings.Contains(e.out.String(), "vicruleforge new fresh") {
		t.Fatalf("应当提示如何继续：\n%s", e.out.String())
	}
}

func TestUnexpressibleThenEditSpec(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "怎么处理", reply: "spec"},
		step{title: "要检查什么", reply: "禁止直接调用 fmt.Println"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "save"},
		step{title: "额外保存", reply: "none"},
	)
	e.gen.outcomes = []error{&stages.UnexpressibleError{Reason: "需要类型信息"}}
	saveDraft(t, e.store, readyDraft("u1"))
	if err := e.run(t, "u1", wizard.Seed{}); err != nil {
		t.Fatal(err)
	}
	if len(e.gen.calls) != 2 || e.gen.calls[1].Spec != "禁止直接调用 fmt.Println" {
		t.Fatalf("calls = %+v", e.gen.calls)
	}
	if !strings.Contains(e.out.String(), "需要类型信息") {
		t.Fatalf("应当显示分诊原因：\n%s", e.out.String())
	}
}

func TestRepairHintIsOptionalAndCancelable(t *testing.T) {
	e := newEnv(t,
		step{title: "修复提示", reply: "检查内层 has"},
		step{title: "修复提示", reply: ""},
		step{title: "修复提示", err: ask.ErrCanceled},
	)
	for _, want := range []string{"检查内层 has", ""} {
		if got, err := e.w.AskRepairHint(); err != nil || got != want {
			t.Fatalf("hint=%q err=%v", got, err)
		}
	}
	if _, err := e.w.AskRepairHint(); !errors.Is(err, ask.ErrCanceled) {
		t.Fatalf("取消输入应保留取消信号：%v", err)
	}
	e.ask.done()
}

func TestRepairExhaustedQuitKeepsDraft(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "怎么处理", reply: "quit"},
	)
	e.gen.outcomes = []error{&pipeline.RepairExhaustedError{Rounds: 3}}
	saveDraft(t, e.store, readyDraft("x1"))
	err := e.run(t, "x1", wizard.Seed{})
	var re *pipeline.RepairExhaustedError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v", err)
	}
	if !e.store.Exists("x1") {
		t.Fatal("草稿应当保留")
	}
}

func TestGenericErrorRetry(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "怎么处理", reply: "generate"},
		step{title: "已通过测试", reply: "quit"},
	)
	e.gen.outcomes = []error{errors.New("网络错误")}
	saveDraft(t, e.store, readyDraft("g1"))
	if err := e.run(t, "g1", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	got, err := e.store.Load("g1")
	if err != nil || got.Result == nil {
		t.Fatalf("成功的结果应当缓存到草稿：%+v, %v", got, err)
	}
}

func TestCancelKeepsFilledSpec(t *testing.T) {
	e := newEnv(t,
		step{title: "要检查什么", reply: "禁止 fmt.Println"},
		step{title: "设计目的", reply: ""},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	err := e.run(t, "c1", wizard.Seed{})
	if !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	got, err := e.store.Load("c1")
	if err != nil || got.Spec != "禁止 fmt.Println" || !got.PurposeConfirmed || got.Purpose != "" {
		t.Fatalf("got = %+v, err = %v", got, err)
	}
	e.ask.script = append(e.ask.script,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	if err := e.run(t, "c1", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	if !strings.Contains(e.out.String(), "设计目的：（未填写）") {
		t.Fatalf("摘要未显示空设计目的：%s", e.out)
	}
}

func TestEditPurposeInvalidatesCachedResultOnlyOnSubmit(t *testing.T) {
	for _, tt := range []struct {
		name, reply, want string
		cancel            bool
	}{
		{"替换", " 新目的\n第二行 ", "新目的\n第二行", false},
		{"清空", "  ", "", false},
		{"未改变", " 旧目的\n", "旧目的", false},
		{"中断", "", "旧目的", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t,
				step{title: "怎么处理这份草稿", reply: "continue"},
				step{title: "已通过测试", reply: "review"},
				step{title: "下一步做什么", reply: "purpose", label: "修改设计目的"},
				step{title: "设计目的", reply: "背景\n## Specification"},
			)
			if tt.cancel {
				e.ask.script = append(e.ask.script, step{title: "设计目的", err: ask.ErrCanceled})
			} else {
				e.ask.script = append(e.ask.script, step{title: "设计目的", reply: tt.reply}, step{title: "下一步做什么", reply: "quit"})
			}
			d := readyDraft("edit")
			d.Purpose, d.Result = "旧目的", sampleResult(d.ID, "old")
			saveDraft(t, e.store, d)
			if err := e.run(t, d.ID, wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
				t.Fatal(err)
			}
			got, err := e.store.Load(d.ID)
			if err != nil || got.Purpose != tt.want || !got.PurposeConfirmed || got.Spec != d.Spec ||
				(got.Result != nil) != (tt.want == d.Purpose) || len(e.ask.rejected) != 1 {
				t.Fatalf("草稿=%+v，拒绝=%q，错误=%v", got, e.ask.rejected, err)
			}
		})
	}
}

func TestResumeSkippingUnconfirmedPurposeKeepsCachedResult(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "设计目的", reply: ""},
		step{title: "已通过测试", reply: "quit"},
	)
	d := readyDraft("cached")
	d.PurposeConfirmed = false
	d.Result = sampleResult(d.ID, "old")
	saveDraft(t, e.store, d)
	if err := e.run(t, d.ID, wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	got, err := e.store.Load(d.ID)
	if err != nil || !got.PurposeConfirmed || got.Purpose != "" || got.Result == nil || *got.Result != *d.Result || len(e.gen.calls) != 0 {
		t.Fatalf("跳过设计目的应保存确认状态并保留缓存：%+v, %v", got, err)
	}
}

func TestResumeRefinementRejectsEmbeddedHeadings(t *testing.T) {
	for _, tt := range []struct {
		name, spec, purpose string
		additional          []string
	}{
		{"旧版补充规范", "旧规范\n\n## 补充规范\n\n- 新增约定", "", nil},
		{"设计目的", "旧规范", "背景\n## Specification", nil},
		{"补充项", "旧规范", "", []string{"第一条", "第二条\n## Purpose"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, step{title: "继续迭代", reply: "continue"})
			old := sampleResult("example", "原规则")
			b := bundle.Bundle{RuleYAML: old.RuleYAML, TestsYAML: old.TestsYAML, Spec: "## Specification\n\n旧规范\n"}
			if err := b.Save(filepath.Join(e.w.BundlesDir, "example"), false); err != nil {
				t.Fatal(err)
			}
			d, err := draft.ForRefine(filepath.Join(e.w.BundlesDir, "example"), b)
			if err != nil {
				t.Fatal(err)
			}
			d.Spec, d.Purpose, d.Additional = tt.spec, tt.purpose, tt.additional
			saveDraft(t, e.store, d)
			before := readFile(t, e.store.Path(d.ID))
			err = e.w.Refine(t.Context(), d.Revision.Dir)
			e.ask.done()
			if err == nil || e.w.Locale.Error(err) != e.w.Locale.T("bundle.spec_heading") {
				t.Fatalf("应拒绝正文中的二级标题：%v", err)
			}
			if len(e.gen.calls) != 0 || readFile(t, e.store.Path(d.ID)) != before {
				t.Fatal("不应生成规则或改动原草稿")
			}
		})
	}
}

func TestSaveAsksBeforeOverwrite(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "已通过测试", reply: "save"},
		step{title: "已存在", reply: "overwrite"},
		step{title: "额外保存", reply: "none"},
	)
	d := readyDraft("o1")
	d.Result = sampleResult(d.ID, "new")
	saveDraft(t, e.store, d)
	dir := filepath.Join(e.cwd, "bundles", d.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := sampleResult(d.ID, "old")
	for name, text := range map[string]string{"rule.yml": old.RuleYAML, "test.yml": old.TestsYAML, "spec.md": "## Specification\n\nold\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.run(t, "o1", wizard.Seed{}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "rule.yml")); got != d.Result.RuleYAML {
		t.Fatalf("got %q", got)
	}
	if len(e.gen.calls) != 0 {
		t.Fatal("有缓存结果时不应重新生成")
	}
}

func TestExtraCopyFailurePreservesPrimary(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "已通过测试", reply: "save"},
		step{title: "额外保存", reply: "other"},
		step{title: "保存到哪个目录", reply: "bad.go"},
	)
	d := readyDraft("example")
	d.Result = sampleResult(d.ID, "ok")
	saveDraft(t, e.store, d)
	if err := e.run(t, d.ID, wizard.Seed{}); err == nil || !strings.Contains(e.w.Locale.Error(err), "额外副本") {
		t.Fatalf("应区分额外副本保存失败：%v", err)
	}
	if readFile(t, filepath.Join(e.w.BundlesDir, d.ID, "rule.yml")) != d.Result.RuleYAML || e.store.Exists(d.ID) {
		t.Fatal("主规则包应已保存，草稿应已清理")
	}
}

func TestRemoveCaseClearsResult(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "已通过测试", reply: "review"},
		step{title: "下一步做什么", reply: "remove"},
		step{title: "删除哪一条", reply: "0"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "第 1 条违规用例", reply: "fmt.Println(2)"},
		step{title: "第 2 条违规用例", reply: ""},
		step{title: "下一步做什么", reply: "quit"},
	)
	d := readyDraft("rm")
	d.Result = &draft.Result{RuleYAML: "x\n", TestsYAML: "x\n"}
	saveDraft(t, e.store, d)
	if err := e.run(t, "rm", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	got, err := e.store.Load("rm")
	if err != nil || got.Result != nil || len(got.Cases) != 1 || got.Cases[0].Code != "fmt.Println(2)\n" {
		t.Fatalf("got = %+v, err = %v", got, err)
	}
}

func TestCorruptDraftStartsOver(t *testing.T) {
	e := newEnv(t, step{title: "要检查什么", err: ask.ErrCanceled})
	p := e.store.Path("bad")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.run(t, "bad", wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.out.String(), "已损坏") {
		t.Fatalf("应当提示草稿损坏：\n%s", e.out.String())
	}
}

func TestSeedSkipsQuestions(t *testing.T) {
	e := newEnv(t,
		step{title: "第 1 条合规用例", reply: ""},
		step{title: "下一步做什么", reply: "quit"},
	)
	seed := wizard.Seed{
		Spec: "禁止 fmt.Println", PurposeSet: true,
		Bad: []draft.Case{{Expect: draft.ExpectInvalid, Source: "bad.go", Code: "fmt.Println(1)\n"}},
	}
	if err := e.run(t, "s1", seed); !errors.Is(err, wizard.ErrAborted) {
		t.Fatalf("err = %v", err)
	}
	if got, err := e.store.Load("s1"); err != nil || !got.PurposeConfirmed || got.Purpose != "" {
		t.Fatalf("显式空目的应视为已确认：%+v, %v", got, err)
	}
}

func TestSeedPurposeStillRequiresSpec(t *testing.T) {
	e := newEnv(t,
		step{title: "要检查什么", reply: "   "},
		step{title: "要检查什么", reply: "规范\n## Purpose"},
		step{title: "要检查什么", reply: "原始规范"},
		step{title: "第 1 条违规用例", err: ask.ErrCanceled},
	)
	if err := e.run(t, "seed", wizard.Seed{PurposeSet: true, Purpose: "背景"}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	got, err := e.store.Load("seed")
	if err != nil || got.Spec != "原始规范" || got.Purpose != "背景" || !got.PurposeConfirmed || len(e.ask.rejected) != 2 {
		t.Fatalf("草稿=%+v，拒绝=%q，错误=%v", got, e.ask.rejected, err)
	}
}

func TestSeedRejectsHeadingsBeforeSave(t *testing.T) {
	for _, seed := range []wizard.Seed{
		{Spec: "规范\n## Purpose"},
		{Spec: "规范", PurposeSet: true, Purpose: "## Specification"},
	} {
		e := newEnv(t)
		if err := e.run(t, "invalid", seed); err == nil || !strings.Contains(e.w.Locale.Error(err), "## ") || e.store.Exists("invalid") {
			t.Fatalf("非法参数不应写入草稿：%+v, %v", seed, err)
		}
	}
}
