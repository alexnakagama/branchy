package ui

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The `?` overlay: helpText in a viewport, in two columns when they fit.

const (
	helpGap = 4
	// helpIndent is the column the descriptions start at; wrapped lines too.
	helpIndent = 13
	helpFooter = "j/k scroll · press any key to close"
	// helpFooterRows are the rows the footer and the blank above it take.
	helpFooterRows = 2
)

func (a *App) openHelp() {
	a.help = true
	a.helpVP = viewport.New()
	a.sizeHelp()
}

// sizeHelp fits the overlay to the window, keeping the scroll position.
func (a *App) sizeHelp() {
	_, _, bodyH := a.geometry()
	// The box adds a border and padding around the text and its footer.
	frameW, frameH := theme.Box.GetHorizontalFrameSize(), theme.Box.GetVerticalFrameSize()
	maxW := max(a.width-frameW, 1)
	text := wrapHelp(helpColumns(helpText, maxW), maxW)
	w := min(max(lipgloss.Width(text), lipgloss.Width(helpFooter)), maxW)
	h := bodyH - frameH - helpFooterRows
	offset := a.helpVP.YOffset()
	a.helpVP.SetWidth(w)
	a.helpVP.SetContent(text)
	a.helpVP.SetHeight(max(min(h, a.helpVP.TotalLineCount()), 1))
	a.helpVP.SetYOffset(offset)
}

func (a *App) helpView() string {
	return theme.Box.Render(a.helpVP.View() + "\n\n" + styleDim.Render(fit(helpFooter, a.helpVP.Width())))
}

// helpKey scrolls the overlay; any other key closes it.
func (a *App) helpKey(msg tea.KeyPressMsg) {
	if !scrollViewport(&a.helpVP, msg) {
		a.help = false
	}
}

// wrapHelp breaks the lines wider than w between words, indenting what is
// carried over to the description column.
func wrapHelp(text string, w int) string {
	indent := min(helpIndent, w/2)
	pad := strings.Repeat(" ", indent)
	var out []string
	for _, line := range strings.Split(text, "\n") {
		for r := []rune(line); len(r) > w && w > 0; r = []rune(line) {
			cut := w
			for i := w; i > indent; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimRight(string(r[:cut]), " "))
			line = pad + strings.TrimLeft(string(r[cut:]), " ")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// helpSections splits the help at the headings: an unindented line after a
// blank one.
func helpSections(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	start := 0
	for i := 1; i < len(lines); i++ {
		if lines[i-1] == "" && lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
			out = append(out, strings.TrimRight(strings.Join(lines[start:i], "\n"), "\n"))
			start = i
		}
	}
	return append(out, strings.Join(lines[start:], "\n"))
}

// helpColumns sets the sections side by side, balanced by height, when both
// columns fit in w cells; otherwise it returns text as it is.
func helpColumns(text string, w int) string {
	sections := helpSections(text)
	total := strings.Count(text, "\n")
	split, lines := 0, 0
	for split < len(sections)-1 && lines < total/2 {
		lines += strings.Count(sections[split], "\n") + 2
		split++
	}
	left := strings.Join(sections[:split], "\n\n")
	right := strings.Join(sections[split:], "\n\n")
	if split == 0 || lipgloss.Width(left)+helpGap+lipgloss.Width(right) > w {
		return text
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", helpGap), right)
}
