package wizard_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/wizard"
)

func TestRefinePassesLocaleToGenerator(t *testing.T) {
	e := newEnv(t,
		step{title: "下一步做什么", reply: "generate"},
		step{title: "修复提示", err: ask.ErrCanceled},
	)
	dir := filepath.Join(e.w.BundlesDir, "example")
	old := sampleResult("example", "original")
	b := bundle.Bundle{RuleYAML: old.RuleYAML, TestsYAML: old.TestsYAML, Spec: "## Specification\n\nAvoid x()\n"}
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	e.w.Generate = func(ctx context.Context, _ lang.Language, _ draft.Draft) (*draft.Result, error) {
		if got := i18n.From(ctx).Tag(); got != "zh-CN" {
			t.Fatalf("locale=%s", got)
		}
		_, err := e.w.AskRepairHint()
		return nil, err
	}
	if err := e.w.Refine(t.Context(), "example"); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	e.ask.done()
}

func TestRefinementResumePreservesOriginal(t *testing.T) {
	e := newEnv(t,
		step{title: "下一步做什么", reply: "purpose", label: "修改设计目的"},
		step{title: "设计目的", reply: "新目的"},
		step{title: "下一步做什么", reply: "spec"},
		step{title: "补充规范", reply: "错误\n## Purpose"},
		step{title: "补充规范", reply: "新增约定"},
		step{title: "下一步做什么", reply: "quit"},
	)
	dir := filepath.Join(e.w.BundlesDir, "example")
	old := sampleResult("example", "原规则")
	b := bundle.Bundle{RuleYAML: old.RuleYAML, TestsYAML: old.TestsYAML, Spec: "## Purpose\n\n旧目的\n\n## Specification\n\n旧规范\n"}
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := e.w.Refine(t.Context(), "example"); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	e.ask.done()
	if !strings.Contains(e.out.String(), "vicruleforge refine example") {
		t.Fatalf("应提示按 ID 恢复：%s", e.out)
	}
	if saved, err := bundle.Load(dir); err != nil || saved != b {
		t.Fatalf("退出迭代不应修改原包：%v %+v", err, saved)
	}
	if err := e.w.Run(t.Context(), "example", wizard.Seed{}); err == nil || !strings.Contains(err.Error(), "refine") {
		t.Fatalf("新建不能接管迭代草稿：%v", err)
	}
	// 便携目录整体搬迁后，主包的绝对路径发生变化。
	moved := filepath.Join(e.cwd, "moved", "bundles")
	if err := os.MkdirAll(filepath.Dir(moved), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(e.w.BundlesDir, moved); err != nil {
		t.Fatal(err)
	}
	e.w.BundlesDir = moved
	dir = filepath.Join(moved, "example")
	e.ask.script = append(e.ask.script,
		step{title: "继续迭代", reply: "continue"},
		step{title: "下一步做什么", reply: "spec"},
		step{title: "补充规范", reply: "第二条\n续行"},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "diff"},
		step{title: "已通过测试", reply: "save"},
		step{title: "已存在", reply: "overwrite"},
		step{title: "额外保存", reply: "none"},
	)
	if err := e.w.Refine(t.Context(), "example"); err != nil {
		t.Fatal(err)
	}
	e.ask.done()
	for _, want := range []string{"-旧目的", "+新目的", "+## Additional specification", "+- 新增约定", "+- 第二条\n+  续行", "-message: 原规则"} {
		if !strings.Contains(e.out.String(), want) {
			t.Fatalf("差异缺少 %q：%s", want, e.out)
		}
	}
	if len(e.gen.calls) != 1 || len(e.gen.calls[0].Cases) != 1 || e.store.Exists("example") || len(e.ask.rejected) != 1 {
		t.Fatalf("历史用例应保留，草稿应清理：%+v", e.gen.calls)
	}
	const want = "## Purpose\n\n新目的\n\n## Specification\n\n旧规范\n\n## Additional specification\n\n- 新增约定\n- 第二条\n  续行\n"
	if got := readFile(t, filepath.Join(dir, "spec.md")); got != want || !strings.Contains(e.out.String(), "# spec.md\n"+want) {
		t.Fatalf("预览或保存的规范不正确：%q\n%s", got, e.out)
	}
}

func TestNewRefineIncludesGeneratedCases(t *testing.T) {
	e := newEnv(t,
		step{title: "怎么处理这份草稿", reply: "continue"},
		step{title: "已通过测试", reply: "refine"},
		step{title: "下一步做什么", reply: "bad"},
		step{title: "第 2 条违规用例", reply: "y()"},
		step{title: "第 3 条违规用例", reply: ""},
		step{title: "下一步做什么", reply: "generate"},
		step{title: "已通过测试", reply: "quit"},
	)
	d := readyDraft("example")
	d.Purpose = "保留目的"
	d.Result = sampleResult(d.ID, "existing")
	saveDraft(t, e.store, d)
	if err := e.run(t, d.ID, wizard.Seed{}); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	in := e.gen.calls[0]
	if in.Spec != d.Spec || in.Purpose != d.Purpose || !in.PurposeConfirmed ||
		in.Revision == nil || in.Revision.LockedCases != 1 || len(in.Cases) != 2 ||
		!strings.Contains(in.Cases[0].Code, "x()") || !strings.Contains(in.Cases[1].Code, "y()") {
		t.Fatalf("应以验证后的用例为基线：%+v", in)
	}
}

func TestRefinementRejectsChangedSource(t *testing.T) {
	e := newEnv(t, step{title: "下一步做什么", reply: "quit"})
	dir := filepath.Join(e.w.BundlesDir, "example")
	old := sampleResult("example", "原规则")
	b := bundle.Bundle{RuleYAML: old.RuleYAML, TestsYAML: old.TestsYAML, Spec: "## Specification\n\n旧规范\n"}
	if err := b.Save(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := e.w.Refine(t.Context(), "example"); !errors.Is(err, wizard.ErrAborted) {
		t.Fatal(err)
	}
	const changed = "## Specification\n\n外部修改\n"
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.w.Refine(t.Context(), "example"); err == nil || !strings.Contains(e.w.Locale.Error(err), "已变化") {
		t.Fatalf("原包被外部修改后必须停止：%v", err)
	}
	if readFile(t, filepath.Join(dir, "spec.md")) != changed {
		t.Fatal("覆盖了外部修改")
	}
}

func TestRefinePreservesLegacyExternalDraft(t *testing.T) {
	e := newEnv(t)
	r := sampleResult("example", "原规则")
	b := bundle.Bundle{RuleYAML: r.RuleYAML, TestsYAML: r.TestsYAML, Spec: "## Specification\n\n旧规范\n"}
	if err := b.Save(filepath.Join(e.w.BundlesDir, "example"), false); err != nil {
		t.Fatal(err)
	}
	d, err := draft.ForRefine(filepath.Join(t.TempDir(), "example"), b)
	if err != nil {
		t.Fatal(err)
	}
	saveDraft(t, e.store, d)
	before := readFile(t, e.store.Path(d.ID))
	for _, err := range []error{e.w.Refine(t.Context(), d.ID), e.w.Run(t.Context(), d.ID, wizard.Seed{})} {
		if err == nil || !strings.Contains(e.w.Locale.Error(err), "外部") {
			t.Fatalf("应提示保留外部草稿：%v", err)
		}
	}
	if readFile(t, e.store.Path(d.ID)) != before {
		t.Fatal("不应修改外部草稿")
	}
}
