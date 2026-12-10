// Package components holds small reusable Bubble Tea widgets: the confirm
// modal, the one-line prompt and the commit-message editor. Styling comes in
// through Theme so all colors stay in internal/ui/styles.go.
package components

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Theme is the set of styles components render with.
type Theme struct {
	Box, Title, Text, Dim, Error lipgloss.Style
	Warn                         lipgloss.Style
	Button, ButtonActive, Danger lipgloss.Style
	// Input and Area restyle the prompt and the editor when they are built;
	// nil keeps Bubbles' own styles, which are made for a dark background.
	Input *textinput.Styles
	Area  *textarea.Styles
	// Section draws a section heading w cells wide, with a count unless n is
	// negative; nil leaves the heading as a dim line.
	Section func(title string, n, w int) string
	// Frame draws a dialog w cells wide inside its border, with the title and
	// kind on it and the key footer inside; nil falls back to Box.
	Frame func(title string, k Kind, body, footer string, w int) string
}

// Kind says how risky a dialog is, which picks its color.
type Kind int

// Dialog kinds.
const (
	KindNormal Kind = iota
	KindWarn
	KindDanger
)

// mark prefixes the title, so the kind still shows without colors.
func (k Kind) mark() string {
	switch k {
	case KindWarn:
		return "! "
	case KindDanger:
		return "✕ "
	}
	return ""
}

// longTitle is the title wrapped to w cells when the border would cut it, to be
// repeated inside the box, and nil when it fits.
func (t Theme) longTitle(title string, w int) []string {
	// The border has a cell more than the content for the title.
	if ansi.StringWidth(title) <= w+1 {
		return nil
	}
	return strings.Split(t.Title.Render(ansi.Wrap(title, w, "")), "\n")
}

// frame renders a dialog through Frame, or as a plain box without one.
func (t Theme) frame(title string, k Kind, body, footer string, w int) string {
	title = k.mark() + title
	if t.Frame != nil {
		return t.Frame(title, k, body, footer, w)
	}
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left,
		t.Title.Render(ansi.Truncate(title, w, "…")), body,
		t.Dim.Render(ansi.Truncate(footer, w, "…"))))
}

// Result is the outcome of feeding a key to a modal.
type Result int

// Modal results.
const (
	Pending Result = iota
	Accepted
	Cancelled
)
