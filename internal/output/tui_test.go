package output

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestPanelCompletion(t *testing.T) {
	for _, msg := range []tea.Msg{tea.KeyMsg{Type: tea.KeyCtrlC}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}, finishMsg{}} {
		final, cmd := model{}.Update(msg)
		_, complete := msg.(finishMsg)
		m := final.(model)
		if !m.finished || m.completed != complete || cmd == nil {
			t.Fatalf("msg=%v model=%+v", msg, m)
		}
	}
}
