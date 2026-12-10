package components

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Dialog describes a confirm modal.
type Dialog struct {
	// Title sits on the border; Yes names the action on the accept button.
	Title, Yes string
	Kind       Kind
	// Body renders the content w cells wide in at most h rows. It must already
	// be sanitized.
	Body func(w, h int) string
	// FocusCancel starts on Cancel; a KindDanger dialog always does.
	FocusCancel bool
}

// Confirm is a yes/no modal. y confirms, n or esc cancels; tab, left and
// right move focus and enter activates the focused button. Destructive
// confirmations start with Cancel focused.
type Confirm struct {
	Destructive bool
	dialog      Dialog
	yes         bool
}

// NewDialog builds a confirm modal from d.
func NewDialog(d Dialog) Confirm {
	danger := d.Kind == KindDanger
	return Confirm{Destructive: danger, dialog: d, yes: !danger && !d.FocusCancel}
}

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

// The width of a confirm follows its content between these, and the screen.
const (
	confirmMinWidth = 40
	confirmMaxWidth = 90
)

// View renders the modal box; height is the room available for it.
func (c Confirm) View(t Theme, width, height int) string {
	limit := max(min(confirmMaxWidth, width-8), 24)
	// Border, padding, the blank rows, the buttons and the footer.
	h := max(height-8, 1)
	render := func(w int) string {
		if c.dialog.Body == nil {
			return ""
		}
		return c.dialog.Body(w, h)
	}
	natural := lipgloss.Width(render(limit))

	label := ansi.Truncate(c.dialog.Yes, max(limit-18, 3), "…")
	yesText, noText := " "+label+"  y ", " Cancel  n "
	yesStyle, noStyle := t.Button, t.Button
	switch {
	case c.dialog.Kind == KindDanger && c.yes:
		yesStyle = t.Danger
	case c.dialog.Kind == KindDanger:
		yesStyle, noStyle = t.Error, t.ButtonActive
	case c.yes:
		yesStyle = t.ButtonActive
	default:
		noStyle = t.ButtonActive
	}
	buttons := lipgloss.JoinHorizontal(lipgloss.Top, yesStyle.Render(yesText), "  ", noStyle.Render(noText))

	w := min(max(natural, lipgloss.Width(buttons), confirmMinWidth), limit)
	body := lipgloss.JoinVertical(lipgloss.Left, render(w), "", buttons)
	return t.frame(c.dialog.Title, c.dialog.Kind, body, "y confirm · n/esc cancel · tab switch", w)
}
