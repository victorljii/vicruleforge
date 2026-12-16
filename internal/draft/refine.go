package draft

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/bundle"
)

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
		return nil, fmt.Errorf("规则和测试的 ID 不一致：%s / %s", m.ID, tests.ID)
	}
	d := &Draft{ID: m.ID, Language: m.Language, Spec: b.Spec, Severity: m.Severity, CasesConfirmed: true}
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
		return fmt.Errorf("不能读取原规则包 %s：%w", r.Dir, err)
	}
	if fingerprint(b) != r.Fingerprint {
		return fmt.Errorf("原规则包 %s 已变化，停止迭代以保留外部修改；请核对后再处理旧草稿", r.Dir)
	}
	return nil
}

// AppendSpec 将非空的补充规范追加到原始规范之后。
func (d *Draft) AppendSpec(text string) {
	if text = strings.TrimSpace(text); text != "" {
		d.Spec = strings.TrimRight(d.Spec, "\r\n") + "\n\n## 补充规范\n\n" + text + "\n"
	}
}
