package components

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Editor is a multi-line modal used for commit messages. ctrl+s submits and
// esc cancels; an empty message can't be submitted.
type Editor struct {
	Title string
	// Submit names what ctrl+s does; "commit" when empty.
	Submit string
	area   textarea.Model
	err    string
}

// NewEditor builds an editor with an initial value.
func NewEditor(title, initial string) (Editor, tea.Cmd) {
	a := textarea.New()
	a.ShowLineNumbers = false
	a.CharLimit = 0
	a.SetValue(initial)
	cmd := a.Focus()
	return Editor{Title: title, area: a}, cmd
}

// Value is the current text.
func (e Editor) Value() string { return e.area.Value() }

// Update handles any message.
func (e Editor) Update(msg tea.Msg) (Editor, tea.Cmd, Result) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc", "ctrl+c":
			return e, nil, Cancelled
		case "ctrl+s":
			if strings.TrimSpace(e.area.Value()) == "" {
				e.err = "commit message is empty"
				return e, nil, Pending
			}
			return e, nil, Accepted
		}
		e.err = ""
	}
	var cmd tea.Cmd
	e.area, cmd = e.area.Update(msg)
	return e, cmd, Pending
}

// View renders the modal box sized to the screen.
func (e Editor) View(t Theme, width, height int) string {
	w := min(max(width-10, 30), 80)
	e.area.SetWidth(w)
	e.area.SetHeight(min(max(height-10, 4), 12))
	parts := []string{t.Title.Render(e.Title), e.area.View()}
	if e.err != "" {
		parts = append(parts, t.Error.Render(e.err))
	}
	submit := e.Submit
	if submit == "" {
		submit = "commit"
	}
	parts = append(parts, t.Dim.Render("ctrl+s: "+submit+"   esc: cancel"))
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}
