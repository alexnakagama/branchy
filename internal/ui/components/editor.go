package components

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Editor is a multi-line modal used for commit messages. ctrl+s submits and
// esc cancels; an empty message can't be submitted. Below the text it counts
// the subject line and reminds about the blank line that should follow it.
type Editor struct {
	Title string
	// Submit names what ctrl+s does; "commit" when empty.
	Submit string
	// FooterTitle and Footer (one line per item) are shown dim under the
	// editor, as many items as fit. FooterTotal counts the items when Footer
	// holds only the first of them. All lines must already be sanitized.
	FooterTitle string
	Footer      []string
	FooterTotal int
	area        textarea.Model
	err         string
}

// SubjectLimit is the subject length past which the counter warns.
const SubjectLimit = 72

// NewEditor builds an editor with an initial value.
func NewEditor(t Theme, title, initial string) (Editor, tea.Cmd) {
	a := textarea.New()
	if t.Area != nil {
		a.SetStyles(*t.Area)
	}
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

	subject, rest, _ := strings.Cut(e.area.Value(), "\n")
	n := utf8.RuneCountInString(subject)
	style := t.Dim
	if n > SubjectLimit {
		style = t.Warn
	}
	status := []string{style.Render(fmt.Sprintf("subject %d/%d", n, SubjectLimit))}
	if second, _, _ := strings.Cut(rest, "\n"); strings.TrimSpace(second) != "" {
		status = append(status, t.Warn.Render("leave line 2 blank"))
	}
	if e.err != "" {
		status = append(status, t.Error.Render(e.err))
	}

	// What the box needs besides the text area and the footer: its frame, the
	// title, the status lines and the key help.
	fixed := t.Box.GetVerticalFrameSize() + len(status) + 2
	// Leave a few rows for the footer before the text area takes its share.
	reserve := len(e.Footer)
	if e.FooterTitle != "" {
		reserve++
	}
	e.area.SetHeight(min(max(height-fixed-min(reserve, 4), 3), 12))

	parts := append([]string{t.Title.Render(e.Title), e.area.View()}, status...)
	for _, l := range e.footerRows(height - fixed - e.area.Height()) {
		parts = append(parts, t.Dim.Render(ansi.Truncate(l, w, "…")))
	}
	submit := e.Submit
	if submit == "" {
		submit = "commit"
	}
	parts = append(parts, t.Dim.Render("ctrl+s: "+submit+"   esc: cancel"))
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

// footerRows is the footer cut to n lines, the last one saying how many items
// were left out.
func (e Editor) footerRows(n int) []string {
	var rows []string
	if e.FooterTitle != "" && n > 0 {
		rows = append(rows, e.FooterTitle)
		n--
	}
	total := max(e.FooterTotal, len(e.Footer))
	switch {
	case n <= 0:
		return rows
	case total <= n && total == len(e.Footer):
		return append(rows, e.Footer...)
	}
	shown := min(n-1, len(e.Footer))
	rows = append(rows, e.Footer[:shown]...)
	return append(rows, fmt.Sprintf("…and %d more", total-shown))
}
