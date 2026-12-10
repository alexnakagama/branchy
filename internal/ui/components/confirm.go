package components

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Confirm is a yes/no modal. y confirms, n or esc cancels; tab, left and
// right move focus and enter activates the focused button. Destructive
// confirmations start with Cancel focused.
type Confirm struct {
	Text        string
	Destructive bool
	yes         bool
}

// NewConfirm builds a confirm modal. text must already be sanitized.
func NewConfirm(text string, destructive bool) Confirm {
	return Confirm{Text: text, Destructive: destructive, yes: !destructive}
}

// FocusCancel makes No the focused button without marking the confirm as
// destructive.
func (c *Confirm) FocusCancel() { c.yes = false }

// Update handles a key press.
func (c Confirm) Update(msg tea.KeyPressMsg) (Confirm, Result) {
	switch msg.String() {
	case "y", "Y":
		return c, Accepted
	case "n", "N", "esc", "ctrl+c":
		return c, Cancelled
	case "tab", "left", "right", "h", "l", "shift+tab":
		c.yes = !c.yes
	case "enter":
		if c.yes {
			return c, Accepted
		}
		return c, Cancelled
	}
	return c, Pending
}

// View renders the modal box.
func (c Confirm) View(t Theme, width int) string {
	w := min(max(width-8, 24), 64)
	yes, no := t.Button.Render(" Yes (y) "), t.Button.Render(" No (n) ")
	if c.yes {
		if c.Destructive {
			yes = t.Danger.Render(" Yes (y) ")
		} else {
			yes = t.ButtonActive.Render(" Yes (y) ")
		}
	} else {
		no = t.ButtonActive.Render(" No (n) ")
	}
	body := lipgloss.JoinVertical(lipgloss.Left,
		t.Text.Width(w).Render(c.Text), "",
		lipgloss.JoinHorizontal(lipgloss.Top, yes, "  ", no))
	return t.Box.Render(body)
}
