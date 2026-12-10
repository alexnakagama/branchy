package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// header is the tab bar and repository summary. When both don't fit, the
// inactive tabs shrink to their numbers.
func (a *App) header() string {
	h := a.headerLine(false)
	if lipgloss.Width(h) > a.width {
		h = a.headerLine(true)
	}
	return fit(h, a.width)
}

func (a *App) headerLine(compact bool) string {
	h := headerName() + strings.Join(a.tabs(compact), "")
	if a.repoLoaded {
		h += " " + a.repoSummary()
	}
	return h
}

// headerName is what precedes the tabs.
func headerName() string { return styleHeader.Render("branchy") + " " }

// tabAt is the view of the tab drawn at column x of the header, if any. A tab
// the window cuts off counts only where it shows.
func (a *App) tabAt(x int) (viewID, bool) {
	if x < 0 || x >= lipgloss.Width(a.header()) {
		return 0, false
	}
	compact := lipgloss.Width(a.headerLine(false)) > a.width
	left := lipgloss.Width(headerName())
	for i, tab := range a.tabs(compact) {
		right := left + lipgloss.Width(tab)
		if x >= left && x < right {
			return viewID(i), true
		}
		left = right
	}
	return 0, false
}

// tabs are the rendered tabs, in viewID order.
func (a *App) tabs(compact bool) []string {
	stash := " 4 Stash "
	if n := len(a.sh.stashes); n > 0 {
		stash = fmt.Sprintf(" 4 Stash (%d) ", n)
	}
	tabs := []string{" 1 Branches ", " 2 Status ", " 3 Log ", stash, " 5 Reflog ", " 6 Worktrees ", " 7 Tags "}
	// Views without a tab light the one they came from.
	active := a.view
	if active == viewFileLog {
		active = a.fl.back
	}
	switch {
	case active == viewRebase && a.rb.fixup:
		active = viewStatus
	case active == viewRebase || active == viewCompare:
		active = viewBranches
	}
	for i := range tabs {
		switch {
		case viewID(i) == active:
			// The caps take the place of the padding, so widths don't jump.
			tabs[i] = styleTabEdge.Render(icons.pillLeft) + styleTabOn.Render(strings.TrimSpace(tabs[i])) +
				styleTabEdge.Render(icons.pillRight)
		case compact:
			tabs[i] = styleTab.Render(fmt.Sprintf(" %d ", i+1))
		default:
			tabs[i] = styleTab.Render(tabs[i])
		}
	}
	return tabs
}

func (a *App) repoSummary() string {
	r := a.repo
	name := r.Branch
	if r.Detached {
		name = "(detached HEAD)"
	}
	s := styleAccent.Render(icons.branch) + " " + styleBold.Render(sanitize(name))
	if r.Upstream != "" {
		s += styleDim.Render(" → "+sanitize(r.Upstream)) + trackText(r.Ahead, r.Behind)
	}
	return s
}

// trackText renders " ↑1 ↓2", for use after a name.
func trackText(ahead, behind int) string {
	if s := trackCell(ahead, behind); s != "" {
		return " " + s
	}
	return ""
}

// trackCell renders "↑1 ↓2".
func trackCell(ahead, behind int) string {
	var parts []string
	if ahead > 0 {
		parts = append(parts, styleGreen.Render(fmt.Sprintf("%s%d", icons.ahead, ahead)))
	}
	if behind > 0 {
		parts = append(parts, styleYellow.Render(fmt.Sprintf("%s%d", icons.behind, behind)))
	}
	return strings.Join(parts, " ")
}
