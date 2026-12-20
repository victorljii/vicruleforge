package draft_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/draft"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

func sample() *draft.Draft {
	return &draft.Draft{
		ID:   "no-fmt-println",
		Spec: "禁止 fmt.Println",
		Cases: []draft.Case{
			{Expect: draft.ExpectInvalid, Source: "a.go#3", Code: "fmt.Println(1)\n"},
			{Expect: draft.ExpectValid, Source: draft.SourcePaste, Code: "log.Println(1)\n"},
		},
		CasesConfirmed: true,
		Result:         &draft.Result{RuleYAML: "id: x\n", TestsYAML: "id: x\n"},
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	d := sample()
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	if d.UpdatedAt.IsZero() {
		t.Fatal("Save 应当更新 UpdatedAt")
	}
	got, err := s.Load(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Spec != d.Spec || len(got.Cases) != 2 || got.Cases[0].Source != "a.go#3" ||
		!got.CasesConfirmed || got.Result == nil || got.Result.RuleYAML != "id: x\n" {
		t.Fatalf("got %+v", got)
	}
	if !s.Exists(d.ID) {
		t.Fatal("Exists 应当为 true")
	}
	entries, _ := os.ReadDir(filepath.Dir(s.Path(d.ID)))
	if len(entries) != 1 {
		t.Fatalf("草稿目录里应当只有 draft.json，实际 %v", entries)
	}
}

func TestLoadMissing(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	if _, err := s.Load("nope"); !errors.Is(err, draft.ErrNotFound) || err.Error() != "draft not found" {
		t.Fatalf("err = %v", err)
	}
	if s.Exists("nope") {
		t.Fatal("Exists 应当为 false")
	}
}

func TestAppendSpecKeepsOriginal(t *testing.T) {
	d := sample()
	original := d.Spec
	d.AppendSpec("第一条\n第二行")
	d.AppendSpec("  ")
	d.AppendSpec("第二条")
	if d.Spec != original || !slices.Equal(d.Additional, []string{"第一条\n第二行", "第二条"}) {
		t.Fatalf("补充规范改写了原文：%q", d.Spec)
	}
}

func TestRefinePurposeRoundTrip(t *testing.T) {
	const text = "## Purpose\n\n说明\n\n## Specification\n\n原文\n\n## Additional specification\n\n- 补充\n  续行\n"
	d, err := draft.ForRefine("", bundle.Bundle{
		RuleYAML:  "id: demo\nlanguage: go\nseverity: warning\nmessage: x\nrule:\n  pattern: x()\n",
		TestsYAML: "id: demo\ninvalid: [x()]\n", Spec: text,
	})
	if err != nil {
		t.Fatal(err)
	}
	store := draft.Store{Dir: t.TempDir()}
	if err := store.Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load("demo")
	if err != nil || !got.PurposeConfirmed || got.Purpose != "说明" || got.Spec != "原文" ||
		got.Document().Markdown() != text || got.Document().Convention() != "原文\n\n## Additional specification\n\n- 补充\n  续行" {
		t.Fatalf("恢复草稿：%+v，错误：%v", got, err)
	}
}

func TestCorruptDraftID(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	p := s.Path("demo")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"id":"另一个"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := s.Load("demo")
	zh, _ := i18n.Match("zh-CN")
	var ce *draft.CorruptError
	if !errors.As(err, &ce) || errors.Unwrap(err) != ce.Err ||
		zh.Error(err) != "草稿文件 "+p+` 已损坏：记录的规则名 "另一个" 与目录不一致` ||
		err.Error() != "corrupt draft file "+p+`: stored rule name "另一个" does not match the directory` {
		t.Fatalf("err = %v", err)
	}
}

func TestCorruptDraftIsQuarantined(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	p := s.Path("bad")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := s.Load("bad")
	var ce *draft.CorruptError
	var syntax *json.SyntaxError
	if !errors.As(err, &ce) || ce.Path != p || !errors.As(err, &syntax) {
		t.Fatalf("err = %v", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); got != "草稿文件 "+p+" 已损坏："+syntax.Error() {
		t.Fatalf("Chinese diagnostic = %q", got)
	}
	bak, err := s.Quarantine("bad")
	if err != nil || bak != p+".bak" {
		t.Fatalf("bak = %q, err = %v", bak, err)
	}
	if s.Exists("bad") {
		t.Fatal("隔离后草稿不应当存在")
	}
	if _, err := os.Stat(bak); err != nil {
		t.Fatal(err)
	}
}

func TestDelete(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	d := sample()
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(s.Path(d.ID))); !os.IsNotExist(err) {
		t.Fatalf("草稿目录应当被删除：%v", err)
	}
}

func TestDeletePreservesBackup(t *testing.T) {
	s := draft.Store{Dir: t.TempDir()}
	d := sample()
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	bak := s.Path(d.ID) + ".bak"
	if err := os.WriteFile(bak, []byte("backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(bak); err != nil || string(b) != "backup" || s.Exists(d.ID) {
		t.Fatalf("只应删除 draft.json：%q, %v", b, err)
	}
	if err := s.Delete(d.ID); !errors.Is(err, draft.ErrNotFound) {
		t.Fatalf("重复删除应提示草稿不存在：%v", err)
	}
}

func TestCodes(t *testing.T) {
	d := sample()
	if got := d.Codes(draft.ExpectInvalid); len(got) != 1 || got[0] != "fmt.Println(1)\n" {
		t.Fatalf("got %q", got)
	}
}
