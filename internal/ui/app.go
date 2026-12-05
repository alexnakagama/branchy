// Package ui holds the Bubble Tea models.
package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

const (
	minWidth  = 60
	minHeight = 15
)

// App is the root model.
type App struct {
	root          string
	width, height int
}

// New returns the root model for the repository at root.
func New(root string) App { return App{root: root} }

// Init implements tea.Model.
func (a App) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return a, tea.Quit
		}
	}
	return a, nil
}

// tooSmall reports whether the terminal is below the supported size.
func (a App) tooSmall() bool {
	return a.width > 0 && (a.width < minWidth || a.height < minHeight)
}

// View implements tea.Model.
func (a App) View() tea.View {
	var s string
	if a.tooSmall() {
		s = fmt.Sprintf("Terminal too small (%dx%d), need at least %dx%d.", a.width, a.height, minWidth, minHeight)
	} else {
		s = fmt.Sprintf("branchy: %s\n\nq to quit", sanitize(a.root))
	}
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}

// sanitize replaces control characters so untrusted text (such as a path)
// can't inject terminal escape sequences.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}
