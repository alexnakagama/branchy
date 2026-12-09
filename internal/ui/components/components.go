// Package components holds small reusable Bubble Tea widgets: the confirm
// modal, the one-line prompt and the commit-message editor. Styling comes in
// through Theme so all colors stay in internal/ui/styles.go.
package components

import (
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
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
}

// Result is the outcome of feeding a key to a modal.
type Result int

// Modal results.
const (
	Pending Result = iota
	Accepted
	Cancelled
)
