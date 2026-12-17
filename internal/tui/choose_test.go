package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/victorljii/vicruleforge/internal/ask"
)

var testChoices = []ask.Choice{{Key: "a", Label: "甲"}, {Key: "b", Label: "乙"}, {Key: "c", Label: "丙"}}

func sendChoose(m chooseModel, msg tea.Msg) (chooseModel, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(chooseModel), cmd
}

func TestChooseNavigateAndEnter(t *testing.T) {
	m := chooseModel{title: "t", choices: testChoices}
	m, _ = sendChoose(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.sel != 2 {
		t.Fatalf("向上应当循环到最后一项，sel = %d", m.sel)
	}
	m, _ = sendChoose(m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = sendChoose(m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := sendChoose(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.done || m.choices[m.sel].Key != "b" || !isQuit(cmd) {
		t.Fatalf("sel = %d, done = %v", m.sel, m.done)
	}
}

func TestChooseDigit(t *testing.T) {
	m := chooseModel{title: "t", choices: testChoices}
	m, _ = sendChoose(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("9")})
	if m.done {
		t.Fatal("超出范围的数字不应选中")
	}
	m, cmd := sendChoose(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	if !m.done || m.choices[m.sel].Key != "c" || !isQuit(cmd) {
		t.Fatalf("sel = %d", m.sel)
	}
}

func TestChooseCtrlC(t *testing.T) {
	m := chooseModel{title: "t", choices: testChoices}
	if !strings.Contains(m.View(), "Enter") {
		t.Fatalf("navigation: %s", m.View())
	}
	m, cmd := sendChoose(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if !m.canceled || !isQuit(cmd) || !strings.Contains(m.View(), "(canceled)") {
		t.Fatalf("Ctrl+C 应当取消：%s", m.View())
	}
}
