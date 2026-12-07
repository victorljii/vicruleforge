package stages

import "fmt"

// Prepare 补全并检查用户示例，加入用例集。
func Prepare(d *Deps, s *Session, bad, good []string) error {
	if err := addUserCases(d, s, ExpectInvalid, bad); err != nil {
		return err
	}
	return addUserCases(d, s, ExpectValid, good)
}

func addUserCases(d *Deps, s *Session, expect Expect, srcs []string) error {
	label := map[Expect]string{ExpectInvalid: "违规", ExpectValid: "合规"}[expect]
	for i, src := range srcs {
		code, err := d.Lang.Normalize(src)
		if err != nil {
			return fmt.Errorf("第 %d 个%s示例无法解析：%w", i+1, label, err)
		}
		s.AddCase(OriginUser, expect, code)
	}
	return nil
}
