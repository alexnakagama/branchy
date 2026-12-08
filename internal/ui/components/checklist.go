package components

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// dangerMark flags a risky row in text: the color is lost on the cursor row and
// without colors, and the end of a long label is cut.
const dangerMark = "! "

// ChecklistItem is one row of a Checklist. Label must already be sanitized.
type ChecklistItem struct {
	Label   string
	Checked bool
	// Danger paints the label as risky (for example: deleting it can lose work).
	Danger bool
}

// Checklist is a modal list of tickable rows. j/k (or the arrows) move,
// space toggles, a ticks every row that is not risky (or clears all when those are ticked),
// enter accepts once at least one row is ticked, esc cancels.
type Checklist struct {
	Title  string
	Items  []ChecklistItem
	cursor int
	hint   string
}

// NewChecklist builds a checklist. The items are copied.
func NewChecklist(title string, items []ChecklistItem) Checklist {
	return Checklist{Title: title, Items: slices.Clone(items)}
}

// Selected returns the indexes of the ticked rows, in order.
func (c Checklist) Selected() []int {
	var sel []int
	for i, it := range c.Items {
		if it.Checked {
			sel = append(sel, i)
		}
	}
	return sel
}

// Update handles a key press.
func (c Checklist) Update(msg tea.KeyPressMsg) (Checklist, Result) {
	c.hint = ""
	switch msg.String() {
	case "esc", "ctrl+c":
		return c, Cancelled
	case "enter":
		if len(c.Selected()) == 0 {
			c.hint = "tick at least one row with space"
			return c, Pending
		}
		return c, Accepted
	case "j", "down":
		c.cursor = max(min(c.cursor+1, len(c.Items)-1), 0)
	case "k", "up":
		c.cursor = max(c.cursor-1, 0)
	case "g", "home":
		c.cursor = 0
	case "G", "end":
		c.cursor = max(len(c.Items)-1, 0)
	case "space", " ":
		if c.cursor < len(c.Items) {
			c.Items = slices.Clone(c.Items)
			c.Items[c.cursor].Checked = !c.Items[c.cursor].Checked
		}
	case "a":
		// Risky rows are never ticked in bulk; they need their own space.
		all := false
		for _, it := range c.Items {
			all = all || (!it.Checked && !it.Danger)
		}
		c.Items = slices.Clone(c.Items)
		for i := range c.Items {
			c.Items[i].Checked = all && !c.Items[i].Danger
		}
	}
	return c, Pending
}

// View renders the modal box; height is the room available for it, and the
// list scrolls to keep the cursor row visible when it does not fit.
func (c Checklist) View(t Theme, width, height int) string {
	w := min(max(width-8, 30), 72)
	// Box border and padding (6 rows), title, blank, blank, footer, hint.
	rows := min(max(height-11, 3), max(len(c.Items), 1))
	start := max(0, min(c.cursor-rows/2, len(c.Items)-rows))

	lines := make([]string, 0, rows)
	for i := start; i < min(start+rows, len(c.Items)); i++ {
		it := c.Items[i]
		mark := "[ ] "
		if it.Checked {
			mark = "[x] "
		}
		if it.Danger {
			mark += dangerMark
		}
		row := ansi.Truncate(mark+it.Label, w, "…")
		switch {
		case i == c.cursor:
			row = t.ButtonActive.Width(w).Render(row)
		case it.Danger:
			row = t.Error.Width(w).Render(row)
		default:
			row = t.Text.Width(w).Render(row)
		}
		lines = append(lines, row)
	}

	title := fmt.Sprintf("%s (%d of %d ticked)", c.Title, len(c.Selected()), len(c.Items))
	parts := []string{t.Title.Render(ansi.Truncate(title, w, "…")), ""}
	parts = append(parts, lines...)
	parts = append(parts, "", t.Dim.Render(ansi.Truncate("space toggle  a all  enter accept  esc cancel", w, "…")))
	if c.hint != "" {
		parts = append(parts, t.Error.Render(c.hint))
	}
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}
