package components

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ChoiceItem is one row of a Choice. Label and Hint must already be sanitized.
type ChoiceItem struct{ Label, Hint string }

// Choice is a modal list to pick exactly one row from. j/k (or the arrows)
// move, enter accepts the row under the cursor, esc cancels.
type Choice struct {
	Title  string
	Items  []ChoiceItem
	cursor int
}

// NewChoice builds a choice with the cursor on the first row. The items are
// copied.
func NewChoice(title string, items []ChoiceItem) Choice {
	return Choice{Title: title, Items: slices.Clone(items)}
}

// Selected returns the index of the row under the cursor.
func (c Choice) Selected() int { return c.cursor }

// Update handles a key press.
func (c Choice) Update(msg tea.KeyPressMsg) (Choice, Result) {
	switch msg.String() {
	case "esc", "ctrl+c":
		return c, Cancelled
	case "enter":
		if len(c.Items) > 0 {
			return c, Accepted
		}
	case "j", "down":
		c.cursor = max(min(c.cursor+1, len(c.Items)-1), 0)
	case "k", "up":
		c.cursor = max(c.cursor-1, 0)
	case "g", "home":
		c.cursor = 0
	case "G", "end":
		c.cursor = max(len(c.Items)-1, 0)
	}
	return c, Pending
}

// View renders the modal box; height is the room available for it, and the
// list scrolls to keep the cursor row visible when it does not fit. The hint of
// the row under the cursor shows in full below the list.
func (c Choice) View(t Theme, width, height int) string {
	w := min(max(width-8, 30), 72)
	var hint string
	if c.cursor < len(c.Items) {
		hint = c.Items[c.cursor].Hint
	}
	// Box border and padding (6 rows), title, blank, blank, hint (2), footer.
	rows := min(max(height-12, 2), max(len(c.Items), 1))
	start := max(0, min(c.cursor-rows/2, len(c.Items)-rows))

	parts := []string{t.Title.Render(ansi.Truncate(c.Title, w, "…")), ""}
	for i := start; i < min(start+rows, len(c.Items)); i++ {
		mark, style := "  ", t.Text
		if i == c.cursor {
			mark, style = "> ", t.ButtonActive
		}
		parts = append(parts, style.Width(w).Render(ansi.Truncate(mark+c.Items[i].Label, w, "…")))
	}
	parts = append(parts, "", t.Dim.Width(w).Render(hint),
		t.Dim.Render(ansi.Truncate("j/k move  enter pick  esc cancel", w, "…")))
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}
