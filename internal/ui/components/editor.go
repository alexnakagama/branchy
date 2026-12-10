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

// Editor is a multi-line modal used for commit messages. enter submits,
// shift+enter starts a new line and esc cancels; an empty message can't be submitted. Below the text it counts
// the subject line and reminds about the blank line that should follow it.
type Editor struct {
	Title string
	// Submit names what enter does; "commit" when empty.
	Submit string
	// Header lines are shown between the title and the text.
	Header []string
	// FooterTitle and Footer (one line per item) are shown under the editor,
	// as many items as fit. FooterRight holds a right-aligned cell per item.
	// FooterTotal counts the items when Footer holds only the first of them.
	// All lines must already be sanitized, and Header, Footer and FooterRight
	// already styled.
	FooterTitle string
	Footer      []string
	FooterRight []string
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
	// Not every terminal tells shift+enter from enter; alt+enter and ctrl+j
	// work where it doesn't.
	a.KeyMap.InsertNewline.SetKeys("shift+enter", "alt+enter", "ctrl+j")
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
		case "enter", "ctrl+s":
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
	// title, the header, the status lines and the key help.
	fixed := t.Box.GetVerticalFrameSize() + len(e.Header) + len(status) + 2
	// Leave a few rows for the footer before the text area takes its share.
	reserve := len(e.Footer)
	if e.FooterTitle != "" {
		reserve++
	}
	e.area.SetHeight(min(max(height-fixed-min(reserve, 4), 3), 12))

	parts := []string{t.Title.Render(e.Title)}
	for _, l := range e.Header {
		parts = append(parts, ansi.Truncate(l, w, "…"))
	}
	parts = append(parts, e.area.View())
	parts = append(parts, status...)

	// e is a copy, so the footer can be laid out in place for this width.
	if e.FooterTitle != "" {
		if t.Section != nil {
			e.FooterTitle = t.Section(e.FooterTitle, -1, w)
		} else {
			e.FooterTitle = t.Dim.Render(e.FooterTitle)
		}
	}
	footer := make([]string, len(e.Footer))
	for i, l := range e.Footer {
		var right string
		if i < len(e.FooterRight) {
			right = e.FooterRight[i]
		}
		footer[i] = alignRight(l, right, w)
	}
	e.Footer = footer
	for _, l := range e.footerRows(height-fixed-e.area.Height(), t.Dim) {
		parts = append(parts, ansi.Truncate(l, w, "…"))
	}
	submit := e.Submit
	if submit == "" {
		submit = "commit"
	}
	help := "enter: " + submit + "   shift+enter: new line   esc: cancel"
	if ansi.StringWidth(help) > w {
		help = "enter: " + submit + "   esc: cancel"
	}
	parts = append(parts, t.Dim.Render(ansi.Truncate(help, w, "…")))
	return t.Box.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

// alignRight puts right at the end of a w-cell row, cutting left to make room
// for it.
func alignRight(left, right string, w int) string {
	if right == "" {
		return ansi.Truncate(left, w, "…")
	}
	rw := ansi.StringWidth(right)
	left = ansi.Truncate(left, max(w-rw-1, 0), "…")
	return left + strings.Repeat(" ", max(w-rw-ansi.StringWidth(left), 1)) + right
}

// footerRows is the footer cut to n lines, the last one saying, in the more
// style, how many items were left out.
func (e Editor) footerRows(n int, more lipgloss.Style) []string {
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
	return append(rows, more.Render(fmt.Sprintf("…and %d more", total-shown)))
}
