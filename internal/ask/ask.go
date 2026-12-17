// Package ask 定义向导向用户提问的接口，终端实现在 internal/tui。
package ask

import "github.com/victorljii/vicruleforge/internal/i18n"

// ErrCanceled 表示用户按了 Ctrl+C。
var ErrCanceled = i18n.NewError("ui.canceled")

type Complete int

const (
	CompleteNone Complete = iota
	// CompleteFiles 在输入以 @ 开头时补全目录和目标语言的源文件。
	CompleteFiles
	// CompleteDirs 补全目录，不要求输入以 @ 开头。
	CompleteDirs
)

// Text 是一次文本提问。
type Text struct {
	Title string
	Hint  string
	// Default 是输入框的初始内容。
	Default   string
	Multiline bool
	Complete  Complete
	// Extensions 是 CompleteFiles 允许的扩展名，含点号。
	Extensions []string
	// Validate 返回错误时输入框保持打开并显示错误。
	Validate func(string) error
}

// Choice 是一次选择提问里的一个选项。
type Choice struct {
	Key   string
	Label string
}

// Prompter 向用户提问。终端实现见 internal/tui。
type Prompter interface {
	Text(t Text) (string, error)
	// Choose 返回被选中项的 Key。
	Choose(title string, choices []Choice) (string, error)
}
