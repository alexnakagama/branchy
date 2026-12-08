// Package components holds small reusable Bubble Tea widgets: the confirm
// modal, the one-line prompt and the commit-message editor. Styling comes in
// through Theme so all colors stay in internal/ui/styles.go.
package components

import (
	"charm.land/lipgloss/v2"
)

// Theme is the set of styles components render with.
type Theme struct {
	Box, Title, Text, Dim, Error lipgloss.Style
	Warn                         lipgloss.Style
	Button, ButtonActive, Danger lipgloss.Style
}

// Result is the outcome of feeding a key to a modal.
type Result int

// Modal results.
const (
	Pending Result = iota
	Accepted
	Cancelled
)
