package draft

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/bundle"
	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

// LoadPrimary 只从主包目录按 ID 建立迭代基线，不接受用户提供的包路径。
func LoadPrimary(root, id string) (*Draft, error) {
	if !rule.ValidID(id) {
		return nil, i18n.NewError("cmd.invalid_id", i18n.Data{"ID": id})
	}
	dir, err := filepath.Abs(filepath.Join(root, id))
	if err != nil {
		return nil, err
	}
	src, err := bundle.Load(dir)
	if err != nil {
		return nil, i18n.Wrap(err, "cmd.bundle.read", i18n.Data{"Dir": dir})
	}
	d, err := ForRefine(dir, src)
	if err != nil {
		return nil, err
	}
	if d.ID != id {
		return nil, i18n.NewError("cmd.bundle.mismatch", i18n.Data{"Dir": dir, "ID": d.ID})
	}
	d.Revision.Primary = true
	return d, nil
}

// External 标识旧版直接从项目目录打开的草稿。首次保存前的草稿没有来源目录。
func (r *Revision) External() bool {
	return r != nil && r.Dir != "" && !r.Primary
}

// ForRefine 只从规则包导入，不依赖之前的运行记录。包含模型补充的历史用例也要保留。
func ForRefine(dir string, b bundle.Bundle) (*Draft, error) {
	m, err := b.Meta()
	if err != nil {
		return nil, err
	}
	tests, err := b.Tests()
	if err != nil {
		return nil, err
	}
	if tests.ID != m.ID {
		return nil, i18n.NewError("draft.test_id_mismatch", i18n.Data{"RuleID": m.ID, "TestID": tests.ID})
	}
	doc, err := bundle.ParseSpec(b.Spec)
	if err != nil {
		return nil, err
	}
	d := &Draft{
		ID: m.ID, Language: m.Language, Severity: m.Severity, CasesConfirmed: true,
		Spec: doc.Spec, Purpose: doc.Purpose, PurposeConfirmed: true, Additional: doc.Additional,
	}
	for _, code := range tests.Invalid {
		d.Cases = append(d.Cases, Case{Expect: ExpectInvalid, Code: code, Source: "test.yml"})
	}
	for _, code := range tests.Valid {
		d.Cases = append(d.Cases, Case{Expect: ExpectValid, Code: code, Source: "test.yml"})
	}
	d.Revision = &Revision{Dir: dir, Fingerprint: fingerprint(b), RuleYAML: b.RuleYAML, LockedCases: len(d.Cases)}
	return d, nil
}

func fingerprint(b bundle.Bundle) string {
	h := sha256.New()
	for _, s := range []string{b.RuleYAML, b.TestsYAML, b.Spec} {
		fmt.Fprintf(h, "%d:", len(s))
		h.Write([]byte(s))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// CheckSource 在恢复或提交修改前检查源包，避免覆盖其他会话的改动。
func (r Revision) CheckSource() error {
	b, err := bundle.Load(r.Dir)
	if err != nil {
		return i18n.Wrap(err, "draft.read_source", i18n.Data{"Dir": r.Dir})
	}
	if fingerprint(b) != r.Fingerprint {
		return i18n.NewError("draft.source_changed", i18n.Data{"Dir": r.Dir})
	}
	return nil
}

// Document 将草稿中的三个字段交给规则包统一渲染。
func (d *Draft) Document() bundle.SpecDocument {
	return bundle.SpecDocument{Purpose: d.Purpose, Spec: d.Spec, Additional: d.Additional}
}

// AppendSpec 每次追加一项，不改写原始规范。
func (d *Draft) AppendSpec(text string) {
	if text = strings.TrimSpace(text); text != "" {
		d.Additional = append(d.Additional, text)
		d.Result = nil
	}
}
