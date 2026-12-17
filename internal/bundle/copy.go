package bundle

import (
	"path/filepath"

	"github.com/victorljii/vicruleforge/internal/i18n"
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
			return "", i18n.NewError("bundle.nested_copy", i18n.Data{"Dir": src})
		}
	}
	return dst, nil
}
