package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/victorljii/vicruleforge/internal/ask"
	"github.com/victorljii/vicruleforge/internal/i18n"
)

type chooseModel struct {
	locale   i18n.Locale
	title    string
	choices  []ask.Choice
	sel      int
	done     bool
	canceled bool
}

func (m chooseModel) Init() tea.Cmd { return nil }

func (m chooseModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	n := len(m.choices)
	switch {
	case k.Type == tea.KeyCtrlC:
		m.canceled = true
		return m, tea.Quit
	case k.Type == tea.KeyUp || k.String() == "k":
		m.sel = (m.sel - 1 + n) % n
	case k.Type == tea.KeyDown || k.String() == "j" || k.Type == tea.KeyTab:
		m.sel = (m.sel + 1) % n
	case k.Type == tea.KeyEnter:
		m.done = true
		return m, tea.Quit
	case k.Type == tea.KeyRunes && len(k.Runes) == 1 && k.Runes[0] >= '1' && k.Runes[0] <= '9':
		if i := int(k.Runes[0] - '1'); i < n {
			m.sel, m.done = i, true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m chooseModel) View() string {
	title := titleStyle.Render("? " + m.title)
	switch {
	case m.done:
		return title + " " + answerStyle.Render(m.choices[m.sel].Label) + "\n"
	case m.canceled:
		return title + " " + hintStyle.Render(m.locale.T("ui.canceled_marker")) + "\n"
	}
	var b strings.Builder
	b.WriteString(title + "\n")
	for i, c := range m.choices {
		line := fmt.Sprintf("%d. %s", i+1, c.Label)
		if i == m.sel {
			b.WriteString(selectedStyle.Render("  › "+line) + "\n")
		} else {
			b.WriteString("    " + line + "\n")
		}
	}
	b.WriteString(hintStyle.Render("  "+m.locale.T("ui.choose_hint")) + "\n")
	return b.String()
}
