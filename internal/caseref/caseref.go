// Package caseref 解析用例输入里的文件引用，例如 @path/to/a.go#10-20，并读取对应的行。
package caseref

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// MaxBytes 是被引用文件的大小上限，过大的文件既无法有效校验，也会浪费模型上下文。
const MaxBytes = 256 << 10

// Ref 指向一个文件；Start 为 0 表示整个文件，否则是从 1 开始、两端包含的行区间。
type Ref struct {
	Path  string
	Start int
	End   int
}

// IsRef 判断输入是不是以 @ 开头的文件引用。
func IsRef(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), "@")
}

// Parse 把 @path、@path#10 或 @path#10-20 解析成引用。
func Parse(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "@") {
		return Ref{}, i18n.NewError("caseref.missing_prefix")
	}
	if strings.ContainsAny(s, "\r\n") {
		return Ref{}, i18n.NewError("caseref.multiline")
	}
	rest := s[1:]
	var path, tail string
	if strings.HasPrefix(rest, `"`) {
		end := strings.Index(rest[1:], `"`)
		if end < 0 {
			return Ref{}, i18n.NewError("caseref.unclosed_quote")
		}
		path, tail = rest[1:end+1], rest[end+2:]
	} else if i := strings.Index(rest, "#"); i >= 0 {
		path, tail = rest[:i], rest[i:]
	} else {
		path = rest
	}
	path = strings.ReplaceAll(path, `\`, "/")
	if path == "" {
		return Ref{}, i18n.NewError("caseref.missing_path")
	}
	r := Ref{Path: path}
	if tail == "" {
		return r, nil
	}
	if !strings.HasPrefix(tail, "#") {
		return Ref{}, i18n.NewError("caseref.invalid_suffix", i18n.Data{"Suffix": tail})
	}
	start, end, err := parseLines(tail[1:])
	if err != nil {
		return Ref{}, err
	}
	r.Start, r.End = start, end
	return r, nil
}

func parseLines(s string) (int, int, error) {
	a, b, isRange := strings.Cut(s, "-")
	start, err := lineNumber(a)
	if err != nil {
		return 0, 0, err
	}
	end := start
	if isRange {
		if end, err = lineNumber(b); err != nil {
			return 0, 0, err
		}
	}
	if start > end {
		return 0, 0, i18n.NewError("caseref.reversed_range", i18n.Data{"Start": start, "End": end})
	}
	return start, end, nil
}

func lineNumber(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "L"))
	if err != nil || n < 1 {
		return 0, i18n.NewError("caseref.invalid_line", i18n.Data{"Line": s})
	}
	return n, nil
}

func (r Ref) String() string {
	s := r.Path
	if strings.ContainsAny(s, " #") {
		s = `"` + s + `"`
	}
	switch {
	case r.Start == 0:
		return s
	case r.Start == r.End:
		return fmt.Sprintf("%s#%d", s, r.Start)
	default:
		return fmt.Sprintf("%s#%d-%d", s, r.Start, r.End)
	}
}

// Read 读取引用的内容，相对路径基于 base；换行统一为 \n，结果以换行结尾。
func Read(base string, r Ref) (string, error) {
	p := filepath.FromSlash(r.Path)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	info, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", i18n.NewError("caseref.not_found", i18n.Data{"Path": r.Path})
	}
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", i18n.NewError("caseref.directory", i18n.Data{"Path": r.Path})
	}
	if info.Size() > MaxBytes {
		return "", i18n.NewError("caseref.too_large", i18n.Data{"Path": r.Path, "Limit": MaxBytes / 1024})
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", i18n.NewError("caseref.not_text", i18n.Data{"Path": r.Path})
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if r.Start == 0 {
		return strings.Join(lines, "\n") + "\n", nil
	}
	if r.End > len(lines) {
		data := i18n.Data{"Path": r.Path, "Count": len(lines), "Start": r.Start}
		if r.End == r.Start {
			return "", i18n.NewError("caseref.line_out_of_range", data)
		}
		data["End"] = r.End
		return "", i18n.NewError("caseref.range_out_of_range", data)
	}
	return strings.Join(lines[r.Start-1:r.End], "\n") + "\n", nil
}
