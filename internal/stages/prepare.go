package stages

import (
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Prepare 补全并检查用户示例，加入用例集。
func Prepare(d *Deps, s *Session, bad, good []string) error {
	return prepare(s, bad, good, d.Lang.Normalize)
}

// PrepareFrozen 仅为片段补全外围结构。完整文件经语言插件校验后保留原始换行和首尾空白。
func PrepareFrozen(d *Deps, s *Session, bad, good []string) error {
	return prepare(s, bad, good, func(src string) (string, error) {
		code, err := d.Lang.Normalize(src)
		if err == nil && strings.TrimSpace(code) == strings.TrimSpace(strings.ReplaceAll(src, "\r\n", "\n")) {
			return src, nil
		}
		return code, err
	})
}

func prepare(s *Session, bad, good []string, normalize func(string) (string, error)) error {
	for _, group := range []struct {
		expect  Expect
		errorID string
		srcs    []string
	}{
		{ExpectInvalid, "stages.invalid_example", bad},
		{ExpectValid, "stages.valid_example", good},
	} {
		for i, src := range group.srcs {
			code, err := normalize(src)
			if err != nil {
				return i18n.Wrap(err, group.errorID, i18n.Data{"Index": i + 1})
			}
			s.AddCase(OriginUser, group.expect, code)
		}
	}
	return nil
}
