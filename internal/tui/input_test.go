package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestInput(spec ask.Text, base string) (inputModel, *clock) {
	c := &clock{t: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}
	m := Terminal{Base: base}.newInput(spec)
	m.now = c.now
	return m, c
}

func send(t *testing.T, m inputModel, msg tea.Msg) (inputModel, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(inputModel), cmd
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	tab   = tea.KeyMsg{Type: tea.KeyTab}
)

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// pressEnterAndWait 模拟一次真实的回车：距上次按键足够久，并且之后没有新按键。
func pressEnterAndWait(t *testing.T, m inputModel, c *clock) (inputModel, tea.Cmd) {
	t.Helper()
	c.advance(time.Second)
	m, cmd := send(t, m, enter)
	if !m.pending {
		t.Fatal("多行模式下回车应当先进入待提交状态")
	}
	if cmd == nil {
		t.Fatal("待提交时应当返回计时命令")
	}
	return send(t, m, submitMsg{seq: m.seq})
}

func TestInputCompletesFilesAndDirs(t *testing.T) {
	root := mkTree(t, "internal/x.go", "a.go")
	m, c := newTestInput(ask.Text{Title: "t", Multiline: true, Complete: ask.CompleteFiles, Extensions: []string{".go"}}, root)
	m, _ = send(t, m, runes("@in"))
	if !m.showCands || len(m.cands) != 1 || m.cands[0].Insert != "internal/" {
		t.Fatalf("cands = %+v", m.cands)
	}
	m, _ = send(t, m, tab)
	if m.ta.Value() != "@internal/" || !m.showCands || m.cands[0].Insert != "internal/x.go" {
		t.Fatalf("value = %q, cands = %+v", m.ta.Value(), m.cands)
	}
	c.advance(time.Second)
	m, _ = send(t, m, enter)
	if m.ta.Value() != "@internal/x.go" || m.showCands || m.pending {
		t.Fatalf("value = %q, showCands = %v, pending = %v", m.ta.Value(), m.showCands, m.pending)
	}
	m, cmd := pressEnterAndWait(t, m, c)
	if !m.done || m.value != "@internal/x.go" || !isQuit(cmd) {
		t.Fatalf("done = %v, value = %q", m.done, m.value)
	}
}

func TestInputCompletionStopsAtLineRange(t *testing.T) {
	root := mkTree(t, "a.go")
	m, _ := newTestInput(ask.Text{Title: "t", Multiline: true, Complete: ask.CompleteFiles, Extensions: []string{".go"}}, root)
	m, _ = send(t, m, runes("@a.go#"))
	if m.showCands {
		t.Fatal("出现 # 后不应再补全")
	}
}

func TestInputEscClosesCandidates(t *testing.T) {
	root := mkTree(t, "a.go")
	m, _ := newTestInput(ask.Text{Title: "t", Multiline: true, Complete: ask.CompleteFiles, Extensions: []string{".go"}}, root)
	m, _ = send(t, m, runes("@"))
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.showCands {
		t.Fatal("Esc 应当关闭候选列表")
	}
}

func TestInputBracketedPaste(t *testing.T) {
	m, c := newTestInput(ask.Text{Title: "t", Multiline: true}, t.TempDir())
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a\nb"), Paste: true})
	m, cmd := pressEnterAndWait(t, m, c)
	if !m.done || m.value != "a\nb" || !isQuit(cmd) {
		t.Fatalf("done = %v, value = %q", m.done, m.value)
	}
}

func TestInputKeyByKeyPaste(t *testing.T) {
	m, c := newTestInput(ask.Text{Title: "t", Multiline: true}, t.TempDir())
	m, _ = send(t, m, runes("a"))
	c.advance(time.Millisecond)
	m, _ = send(t, m, enter)
	if m.pending || m.ta.Value() != "a\n" {
		t.Fatalf("紧跟按键的回车应当是换行：pending = %v, value = %q", m.pending, m.ta.Value())
	}
	c.advance(time.Millisecond)
	m, _ = send(t, m, runes("b"))
	m, _ = pressEnterAndWait(t, m, c)
	if !m.done || m.value != "a\nb" {
		t.Fatalf("done = %v, value = %q", m.done, m.value)
	}
}

func TestInputKeyAfterEnterTurnsItIntoNewline(t *testing.T) {
	m, c := newTestInput(ask.Text{Title: "t", Multiline: true}, t.TempDir())
	m, _ = send(t, m, runes("a"))
	c.advance(time.Second)
	m, _ = send(t, m, enter)
	stale := m.seq
	c.advance(5 * time.Millisecond)
	m, _ = send(t, m, runes("b"))
	m, cmd := send(t, m, submitMsg{seq: stale})
	if m.done || cmd != nil || m.ta.Value() != "a\nb" {
		t.Fatalf("done = %v, value = %q", m.done, m.ta.Value())
	}
}

func TestInputAltEnterInsertsNewline(t *testing.T) {
	m, _ := newTestInput(ask.Text{Title: "t", Multiline: true}, t.TempDir())
	m, _ = send(t, m, runes("a"))
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyCtrlJ})
	if m.ta.Value() != "a\n\n" || m.pending {
		t.Fatalf("value = %q", m.ta.Value())
	}
}

func TestInputValidationKeepsPromptOpen(t *testing.T) {
	spec := ask.Text{Title: "t", Multiline: true, Validate: func(v string) error {
		if v == "" {
			return errors.New("不能为空")
		}
		return nil
	}}
	m, c := newTestInput(spec, t.TempDir())
	m, cmd := pressEnterAndWait(t, m, c)
	if m.done || cmd != nil || !strings.Contains(m.View(), "不能为空") {
		t.Fatalf("done = %v, view = %q", m.done, m.View())
	}
	m, _ = send(t, m, runes("x"))
	if m.errMsg != "" {
		t.Fatal("继续输入后应当清掉错误")
	}
	m, _ = pressEnterAndWait(t, m, c)
	if !m.done || m.value != "x" {
		t.Fatalf("done = %v, value = %q", m.done, m.value)
	}
}

func TestInputCtrlCCancels(t *testing.T) {
	m, _ := newTestInput(ask.Text{Title: "t"}, t.TempDir())
	m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if !m.canceled || !isQuit(cmd) || !strings.Contains(m.View(), "(canceled)") {
		t.Fatalf("Ctrl+C 应当取消：%s", m.View())
	}
}

func TestChineseTerminal(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	term := Terminal{Locale: zh}
	if _, err := term.Choose("test", nil); err == nil || zh.Error(err) != "没有可选项" {
		t.Fatalf("err=%v", err)
	}
	m := term.newInput(ask.Text{Validate: func(string) error { return ask.ErrCanceled }})
	m, _ = send(t, m, enter)
	if !strings.Contains(m.View(), "已取消") {
		t.Fatalf("validation: %s", m.View())
	}
	m.showCands, m.cands = true, make([]Candidate, 9)
	if !strings.Contains(m.View(), "共 9 项") {
		t.Fatalf("completion: %s", m.View())
	}
}

func TestInputSingleLineSubmitsImmediately(t *testing.T) {
	m, _ := newTestInput(ask.Text{Title: "t", Default: "out"}, t.TempDir())
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("\nput"), Paste: true})
	m, cmd := send(t, m, enter)
	if !m.done || m.value != "out put" || !isQuit(cmd) {
		t.Fatalf("done = %v, value = %q", m.done, m.value)
	}
	if !strings.Contains(m.View(), "out put") {
		t.Fatalf("view = %q", m.View())
	}
}

func TestSummarize(t *testing.T) {
	zh, _ := i18n.Match("zh-CN")
	if got := summarize(i18n.Locale{}, "规范\nabc"); got != "规范 … (2 lines)" {
		t.Fatalf("summary=%q", got)
	}
	tests := map[string]string{
		"":                      "（空）",
		"a":                     "a",
		"a\nb\n":                "a …（共 2 行）",
		strings.Repeat("x", 70): strings.Repeat("x", 60) + "…",
	}
	for in, want := range tests {
		if got := summarize(zh, in); got != want {
			t.Errorf("summarize(%q) = %q, want %q", in, got, want)
		}
	}
}
