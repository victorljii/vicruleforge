package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Windows 控制台不支持括号粘贴，粘贴的内容以逐个按键到达，其中的换行就是回车。
// 回车紧跟在上一个按键之后，或者之后很快又有按键，都说明它来自粘贴而不是用户按下的。
const (
	pasteGapBefore = 15 * time.Millisecond
	pasteGapAfter  = 30 * time.Millisecond
)

const (
	visibleCandidates = 8
	maxInputHeight    = 12
)

var newlineToSpace = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

type submitMsg struct{ seq int }

type inputModel struct {
	locale i18n.Locale
	spec   ask.Text
	base   string
	ta     textarea.Model
	now    func() time.Time

	cands     []Candidate
	sel       int
	showCands bool

	errMsg  string
	pending bool
	seq     int
	lastKey time.Time

	done     bool
	canceled bool
	value    string
}

func (t Terminal) newInput(spec ask.Text) inputModel {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Prompt = "┃ "
	ta.CharLimit = 0
	ta.MaxHeight = 0
	ta.KeyMap.InsertNewline.SetEnabled(false)
	ta.FocusedStyle.CursorLine = ta.FocusedStyle.Base
	ta.SetWidth(80)
	ta.Focus()
	ta.SetValue(spec.Default)
	m := inputModel{locale: t.Locale, spec: spec, base: t.Base, ta: ta, now: time.Now}
	m.resize()
	return m
}

func (m inputModel) Init() tea.Cmd { return textarea.Blink }

func (m inputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.ta.SetWidth(max(20, msg.Width-4))
		return m, nil
	case submitMsg:
		if m.pending && msg.seq == m.seq {
			m.pending = false
			return m.submit()
		}
		return m, nil
	case tea.KeyMsg:
		now := m.now()
		gap := now.Sub(m.lastKey)
		m.lastKey = now
		if m.pending {
			m.pending = false
			m.ta.InsertString("\n")
		}
		return m.handleKey(msg, gap)
	}
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return m, cmd
}

func (m inputModel) handleKey(msg tea.KeyMsg, gap time.Duration) (tea.Model, tea.Cmd) {
	completing := m.showCands && len(m.cands) > 0
	switch {
	case msg.Type == tea.KeyCtrlC:
		m.canceled = true
		return m, tea.Quit
	case completing && msg.Type == tea.KeyUp:
		m.sel = (m.sel - 1 + len(m.cands)) % len(m.cands)
		return m, nil
	case completing && msg.Type == tea.KeyDown:
		m.sel = (m.sel + 1) % len(m.cands)
		return m, nil
	case completing && (msg.Type == tea.KeyTab || (msg.Type == tea.KeyEnter && !msg.Alt && !msg.Paste)):
		m.accept()
		return m, nil
	case msg.Type == tea.KeyEsc:
		m.showCands = false
		return m, nil
	case (msg.Type == tea.KeyEnter && msg.Alt) || msg.Type == tea.KeyCtrlJ:
		if m.spec.Multiline {
			m.ta.InsertString("\n")
			m.edited()
		}
		return m, nil
	case msg.Type == tea.KeyEnter:
		if !m.spec.Multiline {
			return m.submit()
		}
		if gap < pasteGapBefore {
			m.ta.InsertString("\n")
			m.edited()
			return m, nil
		}
		m.pending = true
		m.seq++
		seq := m.seq
		return m, tea.Tick(pasteGapAfter, func(time.Time) tea.Msg { return submitMsg{seq: seq} })
	case msg.Type == tea.KeyTab:
		m.ta.InsertString("\t")
		m.edited()
		return m, nil
	case msg.Paste && !m.spec.Multiline:
		m.ta.InsertString(newlineToSpace.Replace(string(msg.Runes)))
		m.edited()
		return m, nil
	}
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	m.edited()
	return m, cmd
}

func (m *inputModel) edited() {
	m.errMsg = ""
	m.resize()
	m.refresh()
}

func (m *inputModel) resize() {
	m.ta.SetHeight(min(max(m.ta.LineCount(), 1), maxInputHeight))
}

// completionInput 返回需要补全的路径文本；不处于补全状态时 ok 为 false。
func (m *inputModel) completionInput() (string, bool) {
	v := m.ta.Value()
	if strings.ContainsAny(v, "\n#") {
		return "", false
	}
	switch m.spec.Complete {
	case ask.CompleteFiles:
		v = strings.TrimLeft(v, " ")
		if !strings.HasPrefix(v, "@") {
			return "", false
		}
		return v[1:], true
	case ask.CompleteDirs:
		return v, true
	}
	return "", false
}

func (m *inputModel) refresh() {
	typed, ok := m.completionInput()
	if !ok {
		m.cands, m.showCands = nil, false
		return
	}
	m.cands = Complete(m.base, typed, m.spec.Complete, m.spec.Extensions...)
	m.sel = 0
	m.showCands = len(m.cands) > 0
}

func (m *inputModel) accept() {
	c := m.cands[m.sel]
	prefix := ""
	if m.spec.Complete == ask.CompleteFiles {
		prefix = "@"
	}
	m.ta.SetValue(prefix + c.Insert)
	m.ta.CursorEnd()
	m.errMsg = ""
	if c.Dir {
		m.refresh()
	} else {
		m.cands, m.showCands = nil, false
	}
}

func (m inputModel) submit() (tea.Model, tea.Cmd) {
	v := m.ta.Value()
	if m.spec.Validate != nil {
		if err := m.spec.Validate(v); err != nil {
			m.errMsg = m.locale.Error(err)
			return m, nil
		}
	}
	m.done, m.value = true, v
	m.showCands = false
	return m, tea.Quit
}

func (m inputModel) View() string {
	title := titleStyle.Render("? " + m.spec.Title)
	switch {
	case m.done:
		return title + " " + answerStyle.Render(summarize(m.locale, m.value)) + "\n"
	case m.canceled:
		return title + " " + hintStyle.Render(m.locale.T("ui.canceled_marker")) + "\n"
	}
	var b strings.Builder
	b.WriteString(title + "\n")
	if m.spec.Hint != "" {
		b.WriteString(hintStyle.Render("  "+m.spec.Hint) + "\n")
	}
	b.WriteString(m.ta.View() + "\n")
	if m.showCands {
		start := max(0, min(m.sel-visibleCandidates/2, len(m.cands)-visibleCandidates))
		end := min(len(m.cands), start+visibleCandidates)
		for i := start; i < end; i++ {
			if i == m.sel {
				b.WriteString(selectedStyle.Render("  › "+m.cands[i].Name) + "\n")
			} else {
				b.WriteString("    " + m.cands[i].Name + "\n")
			}
		}
		if len(m.cands) > visibleCandidates {
			hint := m.locale.T("ui.completion_hint", i18n.Data{"Count": len(m.cands)})
			b.WriteString(hintStyle.Render("    "+hint) + "\n")
		}
	}
	if m.errMsg != "" {
		b.WriteString(errorStyle.Render("  "+m.errMsg) + "\n")
	}
	return b.String()
}

// summarize 把提交的内容压成一行，留在终端历史里。
func summarize(locale i18n.Locale, v string) string {
	v = strings.TrimRight(v, "\n")
	if strings.TrimSpace(v) == "" {
		return locale.T("ui.empty")
	}
	lines := strings.Split(v, "\n")
	first := []rune(strings.TrimSpace(lines[0]))
	s := string(first)
	if len(first) > 60 {
		s = string(first[:60]) + "…"
	}
	if len(lines) > 1 {
		return locale.T("ui.multiline", i18n.Data{"First": s, "Count": len(lines)})
	}
	return s
}
