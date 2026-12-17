// Package tui 用 Bubble Tea 在终端里实现 ask.Prompter。每次提问运行一个内联小程序，不占满屏幕。
package tui

import (
	"errors"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	answerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	hintStyle     = lipgloss.NewStyle().Faint(true)
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

// Terminal 是 ask.Prompter 的终端实现；Base 是补全和相对路径的起点。
type Terminal struct {
	Locale i18n.Locale
	In     io.Reader
	Out    io.Writer
	Base   string
}

// IsTerminal 判断 f 是不是交互终端。
func IsTerminal(f *os.File) bool {
	return term.IsTerminal(f.Fd())
}

// Text 提出一次文本问题并返回答案。
func (t Terminal) Text(spec ask.Text) (string, error) {
	final, err := t.run(t.newInput(spec))
	if err != nil {
		return "", err
	}
	m := final.(inputModel)
	if m.canceled {
		return "", ask.ErrCanceled
	}
	return m.value, nil
}

// Choose 提出一次选择并返回被选中项的 Key。
func (t Terminal) Choose(title string, choices []ask.Choice) (string, error) {
	if len(choices) == 0 {
		return "", i18n.NewError("ui.no_choices")
	}
	final, err := t.run(chooseModel{locale: t.Locale, title: title, choices: choices})
	if err != nil {
		return "", err
	}
	m := final.(chooseModel)
	if m.canceled {
		return "", ask.ErrCanceled
	}
	return m.choices[m.sel].Key, nil
}

func (t Terminal) run(m tea.Model) (tea.Model, error) {
	final, err := tea.NewProgram(m, tea.WithInput(t.In), tea.WithOutput(t.Out)).Run()
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) {
		return nil, ask.ErrCanceled
	}
	return final, err
}
