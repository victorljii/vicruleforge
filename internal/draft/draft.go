// Package draft 持久化交互式创建中的规则草稿，中途退出后可以接着编辑。
package draft

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/rule"
)

const (
	ExpectInvalid = "invalid"
	ExpectValid   = "valid"
	// SourcePaste 标记直接粘贴的用例。
	SourcePaste = "paste"
	// SourceAI 标记由 AI 生成、经用户审阅保留的用例。
	SourceAI = "ai"
)

var ErrNotFound = i18n.NewError("draft.not_found")

// CorruptError 表示草稿文件存在但内容无法使用。
type CorruptError struct {
	Path string
	Err  error
}

func (e *CorruptError) Error() string {
	return e.Localize(i18n.Locale{})
}

func (e *CorruptError) Localize(l i18n.Locale) string {
	return l.T("draft.corrupt_file", i18n.Data{"Path": e.Path, "Err": l.Error(e.Err)})
}

func (e *CorruptError) Unwrap() error { return e.Err }

// Case 保存录入时的代码内容；Source 只用于展示来源。
type Case struct {
	Expect string `json:"expect"`
	Source string `json:"source"`
	Code   string `json:"code"`
}

// Result 是已经通过测试的规则文件和测试文件。
type Result struct {
	RuleYAML  string `json:"rule_yaml"`
	TestsYAML string `json:"tests_yaml"`
}

// Revision 保存迭代的来源和最近一次通过验证的规则。尚未首次保存的规则没有来源目录。
type Revision struct {
	Dir         string `json:"dir,omitempty"`
	Primary     bool   `json:"primary,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	RuleYAML    string `json:"rule_yaml"`
	LockedCases int    `json:"locked_cases"`
}

// Draft 是一条规则的创建进度，可以中断后继续。
type Draft struct {
	ID               string    `json:"id"`
	Language         string    `json:"language,omitempty"`
	Spec             string    `json:"spec"`
	Purpose          string    `json:"purpose"`
	PurposeConfirmed bool      `json:"purpose_confirmed"`
	Additional       []string  `json:"additional,omitempty"`
	Severity         string    `json:"severity,omitempty"`
	Cases            []Case    `json:"cases"`
	CasesConfirmed   bool      `json:"cases_confirmed"`
	Result           *Result   `json:"result,omitempty"`
	Revision         *Revision `json:"revision,omitempty"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Codes 返回期望为 expect 的用例代码。
func (d *Draft) Codes(expect string) []string {
	var out []string
	for _, c := range d.Cases {
		if c.Expect == expect {
			out = append(out, c.Code)
		}
	}
	return out
}

// Count 返回期望为 expect 的用例数。
func (d *Draft) Count(expect string) int {
	return len(d.Codes(expect))
}

// Store 把每个草稿存成 Dir/<id>/draft.json。
type Store struct {
	Dir string
}

// Path 返回该规则名对应的草稿文件路径。
func (s Store) Path(id string) string {
	return filepath.Join(s.Dir, id, "draft.json")
}

// Exists 报告该规则名是否已有草稿。
func (s Store) Exists(id string) bool {
	_, err := os.Stat(s.Path(id))
	return err == nil
}

// Entry 仅保留列表需要的摘要，不在内存里累积所有草稿的代码和生成结果。
type Entry struct {
	ID, Language   string
	Invalid, Valid int
	UpdatedAt      time.Time
	Corrupt        bool
	Refining       bool
	External       bool
}

// List 按更新时间倒序列出草稿，同一时间保留 ReadDir 的规则名顺序。
func (s Store) List() ([]Entry, error) {
	dirs, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Wrap(err, "draft.read_dir")
	}
	var entries []Entry
	for _, dir := range dirs {
		id := dir.Name()
		if !dir.IsDir() || !rule.ValidID(id) {
			continue
		}
		d, err := s.Load(id)
		var corrupt *CorruptError
		switch {
		case errors.Is(err, ErrNotFound):
			continue
		case errors.As(err, &corrupt):
			entries = append(entries, Entry{ID: id, Corrupt: true})
		case err != nil:
			return nil, err
		default:
			entries = append(entries, Entry{
				ID: id, Language: d.Language, UpdatedAt: d.UpdatedAt,
				Invalid: d.Count(ExpectInvalid), Valid: d.Count(ExpectValid),
				Refining: d.Revision != nil && d.Revision.Primary,
				External: d.Revision.External(),
			})
		}
	}
	slices.SortStableFunc(entries, func(a, b Entry) int {
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return entries, nil
}

// Load 读取草稿；文件损坏时返回 *CorruptError。
func (s Store) Load(id string) (*Draft, error) {
	p := s.Path(id)
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, i18n.Wrap(err, "draft.read_file")
	}
	var d Draft
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, &CorruptError{Path: p, Err: err}
	}
	if d.ID != id {
		return nil, &CorruptError{Path: p, Err: i18n.NewError("draft.id_mismatch", i18n.Data{"ID": d.ID})}
	}
	return &d, nil
}

// Save 先写临时文件再改名，中途中断不会留下写了一半的草稿。
func (s Store) Save(d *Draft) error {
	p := s.Path(d.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return i18n.Wrap(err, "draft.create_dir")
	}
	d.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "draft-*.tmp")
	if err != nil {
		return i18n.Wrap(err, "draft.save_file")
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return i18n.Wrap(err, "draft.save_file")
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return i18n.Wrap(err, "draft.save_file")
	}
	return nil
}

// Delete 只删除当前草稿，保留隔离的备份及其他文件。
func (s Store) Delete(id string) error {
	if !rule.ValidID(id) {
		return i18n.NewError("draft.invalid_id", i18n.Data{"ID": id})
	}
	root, err := os.OpenRoot(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return i18n.Wrap(err, "draft.open_dir")
	}
	defer root.Close()
	err = root.Remove(filepath.Join(id, "draft.json"))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return i18n.Wrap(err, "draft.delete_file")
	}
	_ = root.Remove(id) // 仅尝试清理空目录。
	return nil
}

// Quarantine 把损坏的草稿改名为 draft.json.bak，返回新路径。
func (s Store) Quarantine(id string) (string, error) {
	p := s.Path(id)
	bak := p + ".bak"
	if err := os.Rename(p, bak); err != nil {
		return "", i18n.Wrap(err, "draft.quarantine_file")
	}
	return bak, nil
}
