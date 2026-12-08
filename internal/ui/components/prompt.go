package components

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// PromptLimit is the most characters a Prompt holds.
const PromptLimit = 255

// Prompt is a one-line input modal. enter submits, esc cancels. Validate, if
// set, runs on submit and keeps the modal open while it returns an error.
type Prompt struct {
	Title    string
	Validate func(string) error
	input    textinput.Model
	err      string
}

// NewPrompt builds a prompt with an initial value.
func NewPrompt(t Theme, title, initial string, validate func(string) error) (Prompt, tea.Cmd) {
	in := textinput.New()
	if t.Input != nil {
		in.SetStyles(*t.Input)
	}
	in.CharLimit = PromptLimit
	in.SetValue(initial)
	cmd := in.Focus()
	return Prompt{Title: title, Validate: validate, input: in}, cmd
}

// Value is the current text, trimmed.
func (p Prompt) Value() string { return strings.TrimSpace(p.input.Value()) }

// Update handles any message.
func (p Prompt) Update(msg tea.Msg) (Prompt, tea.Cmd, Result) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc", "ctrl+c":
			return p, nil, Cancelled
		case "enter":
			if p.Validate != nil {
				if err := p.Validate(p.Value()); err != nil {
					p.err = err.Error()
					return p, nil, Pending
				}
			}
			return p, nil, Accepted
		}
		p.err = ""
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return p, cmd, Pending
}

// View renders the modal box.
func (p Prompt) View(t Theme, width int) string {
	w := min(max(width-8, 24), 64)
	p.input.SetWidth(w - 2)
	parts := []string{t.Title.Render(p.Title), p.input.View()}
	if p.err != "" {
		parts = append(parts, t.Error.Render(p.err))
	}
	parts = append(parts, t.Dim.Render("enter: ok   esc: cancel"))
	return t.Box.Width(w + 4).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}
