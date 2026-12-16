package bundle

import (
	"fmt"
	"path/filepath"
)

// CopyDir 解析额外副本的位置。空返回值表示与主包相同，无需再写。
func CopyDir(primary, parent, id string) (string, error) {
	src, err := filepath.Abs(primary)
	if err != nil {
		return "", err
	}
	dst, err := filepath.Abs(filepath.Join(parent, id))
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(src, dst); err == nil {
		if rel == "." {
			return "", nil
		}
		if filepath.IsLocal(rel) {
			return "", fmt.Errorf("不能在主规则包 %s 内保存额外副本", src)
		}
	}
	return dst, nil
}
