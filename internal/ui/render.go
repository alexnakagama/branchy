package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// tooSmall reports whether the terminal is below the supported size.
func (a *App) tooSmall() bool {
	return a.width > 0 && (a.width < minWidth || a.height < minHeight)
}

// bannerText is the warning shown under the header, if any.
func (a *App) bannerText() string { return bannerFor(a.repo, a.op) }

// geometry computes pane sizes from the window size.
func (a *App) geometry() (leftW, rightW, bodyH int) {
	bodyH = a.height - 2 // header and footer
	if a.bannerText() != "" {
		bodyH--
	}
	if len(a.list().idx) == 0 {
		// Nothing to show beside an empty list: it takes the whole width.
		return a.width, 0, bodyH
	}
	if a.view == viewFileLog && a.fl.blame.on {
		return a.width, 0, bodyH // code needs the width
	}
	if a.view == viewBranches {
		// The list takes what its rows need, up to half the width.
		leftW = min(max(a.br.prefWidth(), 28), a.width/2, a.width-20)
		return leftW, a.width - leftW, bodyH
	}
	leftW = min(max(a.width*2/5, 28), a.width-20)
	rightW = a.width - leftW
	return
}

// layout sizes the lists and the viewport after any change.
func (a *App) layout() {
	if a.width == 0 || a.tooSmall() {
		return
	}
	_, rightW, bodyH := a.geometry()
	listH := bodyH - 2 // borders; the title sits on the top one
	a.br.list.setHeight(listH)
	a.st.list.setHeight(listH - len(a.st.header()))
	a.lg.list.setHeight(listH)
	a.sh.list.setHeight(listH)
	a.rl.list.setHeight(listH)
	a.wt.list.setHeight(listH)
	a.tg.list.setHeight(listH)
	a.cv.list.setHeight(listH - len(a.cv.header()))
	a.rb.list.setHeight(listH - len(a.rb.header()))
	a.fl.list.setHeight(listH)
	a.fl.blame.list.setHeight(listH)
	if rightW == 0 {
		a.detailFocus = false
	} else {
		a.dt.resize(paneInner(rightW), listH)
	}
	if a.help {
		a.sizeHelp()
	}
	if a.pal != nil {
		a.sizePalette()
	}
}

// View implements tea.Model.
func (a *App) View() tea.View {
	var s string
	switch {
	case a.tooSmall():
		s = fmt.Sprintf("Terminal too small (%dx%d), need at least %dx%d.", a.width, a.height, minWidth, minHeight)
	case a.width == 0:
		s = "branchy: " + sanitize(a.root)
	default:
		s = a.render()
	}
	v := tea.NewView(s)
	v.AltScreen = true
	v.ReportFocus = autoRefresh
	if a.mouse {
		// Clicks and the wheel; no events for mere movement.
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func (a *App) render() string {
	leftW, rightW, bodyH := a.geometry()
	parts := []string{a.header()}
	if b := a.bannerText(); b != "" {
		parts = append(parts, styleBanner.Render(padTo(fit(b, a.width), a.width)))
	}

	a.list().blurred = a.detailFocus
	left := pane(a.leftTitle(), a.leftBody(paneInner(leftW)), leftW, bodyH, !a.detailFocus)
	body := left
	if rightW > 0 {
		right := pane(a.rightTitle(), a.detailBody(paneInner(rightW), bodyH-2), rightW, bodyH, a.detailFocus)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	var box string
	switch {
	case a.modal != nil:
		box = a.modalView(bodyH)
	case a.pal != nil:
		box = a.paletteView()
	case a.help:
		box = a.helpView()
	}
	if box != "" {
		body = overlay(dimmed(body), box, a.width, bodyH)
	}
	parts = append(parts, body, a.footer())
	return strings.Join(parts, "\n")
}

func (a *App) rightTitle() string {
	if a.dt.title == "" {
		return ""
	}
	return styleBorderTitle.Render(sanitize(a.dt.title)) + a.hunkTitle()
}

func (a *App) leftTitle() string {
	l := a.list()
	var name string
	switch a.view {
	case viewStatus:
		name = "Changes"
	case viewLog:
		name = a.lg.title()
	case viewStash:
		name = "Stashes"
	case viewReflog:
		name = "Reflog"
	case viewWorktrees:
		name = "Worktrees"
	case viewTags:
		name = "Tags"
	case viewCompare:
		name = "Changed files"
	case viewFileLog:
		name = a.fl.title()
	case viewRebase:
		name = "Rebase"
		if a.rb.fixup {
			name = "Fix staged changes into…"
		}
	default:
		name = "Branches"
	}
	switch {
	case l.filtering:
		return styleBorderTitle.Render("/ " + sanitize(l.filter) + "▏")
	case l.filter != "":
		return styleBorderTitle.Render(name) + styleDim.Render(" (filter: "+sanitize(l.filter)+")")
	case a.view == viewLog && a.lg.shownQuery != "":
		return styleBorderTitle.Render(name) // it already has the count
	}
	return styleBorderTitle.Render(name) + styleDim.Render(fmt.Sprintf(" (%d)", l.count()))
}

func (a *App) leftBody(w int) string {
	switch a.view {
	case viewStatus:
		lines := make([]string, 0, 4)
		for _, h := range a.st.header() {
			lines = append(lines, fit(h, w))
		}
		return strings.Join(append(lines, a.st.render(w)), "\n")
	case viewLog:
		return a.lg.render(w)
	case viewStash:
		return a.sh.render(w)
	case viewReflog:
		return a.rl.render(w)
	case viewWorktrees:
		return a.wt.render(w)
	case viewTags:
		return a.tg.render(w)
	case viewCompare:
		return a.cv.render(w)
	case viewRebase:
		return a.rb.render(w)
	case viewFileLog:
		if a.fl.blame.on {
			return a.fl.blame.render(w)
		}
		return a.fl.render(w)
	}
	return a.br.render(w)
}

// paneInner is the width of a pane's content: the border takes one cell on each
// side and the padding another. Bodies are sized to it; views never pad
// themselves.
func paneInner(w int) int { return max(w-4, 1) }

// pane draws a bordered pane with its title on the top edge, exactly w x h
// cells. title must already be sanitized.
func pane(title, content string, w, h int, focused bool) string {
	box, edge := stylePane, styleEdge
	if focused {
		box, edge = stylePaneOn, styleEdgeOn
		if monochrome {
			title = focusTitle(title)
		}
	}
	return paneTop(title, w, edge, focused) + "\n" + box.BorderTop(false).Padding(0, 1).Width(w).Height(h-1).Render(content)
}

// focusTitle marks the title of the focused pane when its colored border can't.
func focusTitle(title string) string {
	mark := styleBold.Render(icons.focus)
	if title == "" {
		return mark
	}
	return mark + " " + title
}

// paneTop is "╭─ title ───╮", w cells wide. The title of a focused pane is
// bold, unless colors are off: there focusTitle marks it.
func paneTop(title string, w int, edge lipgloss.Style, focused bool) string {
	b := lipgloss.RoundedBorder()
	inner := w - 2
	if focused && !monochrome && ansi.Strip(title) != "" {
		title = styleBold.Render(ansi.Strip(title))
	}
	// "─ " before the title and " " after it.
	if title = fit(title, inner-3); title == "" {
		return edge.Render(b.TopLeft + strings.Repeat(b.Top, max(inner, 0)) + b.TopRight)
	}
	rest := inner - 3 - lipgloss.Width(title)
	return edge.Render(b.TopLeft+b.Top) + " " + title + " " + edge.Render(strings.Repeat(b.Top, max(rest, 0))+b.TopRight)
}

// emptyState is the centered placeholder of a pane with nothing to list: an
// icon, what is missing and what to do about it. h <= 0 means unbounded.
func emptyState(icon, title, hint string, w, h int) string {
	lines := []string{styleAccent.Render(icon), "", styleBold.Render(title)}
	if hint != "" {
		lines = append(lines, styleDim.Render(hint))
	}
	block := lipgloss.NewStyle().Width(max(w, 1)).Align(lipgloss.Center)
	text := block.Render(strings.Join(lines, "\n"))
	if h <= 0 {
		return text
	}
	if lipgloss.Height(text) > h {
		// Too short for the icon: keep the words.
		text = block.Render(strings.Join(lines[2:], "\n"))
	}
	rows := splitLines(lipgloss.PlaceVertical(h, lipgloss.Center, text))
	return joinLines(rows[:min(len(rows), h)])
}

// sectionRule is a section heading: the title, its count (left out when n is
// negative) and a faint rule out to w cells.
func sectionRule(title string, n, w int) string {
	head := styleSection.Render(title)
	if n >= 0 {
		head += styleDim.Render(" · " + strconv.Itoa(n))
	}
	head += " "
	rest := w - lipgloss.Width(head)
	if rest < 0 {
		return ansi.Truncate(head, max(w, 0), "")
	}
	return head + styleRule.Render(strings.Repeat("─", rest))
}

// kvLine draws a kvBlock row whose value is already styled and sanitized, such
// as a pill: kvBlock would sanitize its colors away. keyW is the key column.
func kvLine(key string, keyW int, val string, width int) string {
	line := styleDim.Render(padTo(key, keyW)) + "  " + val
	if width > 0 {
		line = fit(line, width)
	}
	return line
}

// dayBreaks returns, for each date of a newest-first list, the label of the
// day separator that goes before it, or "". Only a strictly earlier day than
// the last separator's starts a new one, so dates out of order can't make it
// flicker. A zero date gets none and doesn't reset the day.
func dayBreaks(dates []time.Time, now time.Time) []string {
	out := make([]string, len(dates))
	var last time.Time
	for i, t := range dates {
		if t.IsZero() {
			continue
		}
		d := t.In(now.Location())
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
		if last.IsZero() || day.Before(last) {
			last = day
			out[i] = dayLabel(d, now)
		}
	}
	return out
}

// noMatch is the placeholder of a filter that hides every row.
func noMatch(w, h int) string {
	return emptyState(icons.search, "No match.", "esc clears the filter", w, h)
}

// detailBody is the content of the right pane.
func (a *App) detailBody(w, h int) string {
	if a.view == viewStatus && a.repoLoaded && len(a.st.entries) == 0 {
		return emptyState(icons.clean, "Working tree clean", "", w, h)
	}
	return a.dt.vp.View()
}
