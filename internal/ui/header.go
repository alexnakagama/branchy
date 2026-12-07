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
	stash := " 4 Stash "
	if n := len(a.sh.stashes); n > 0 {
		stash = fmt.Sprintf(" 4 Stash (%d) ", n)
	}
	tabs := []string{" 1 Branches ", " 2 Status ", " 3 Log ", stash, " 5 Reflog ", " 6 Worktrees "}
	// Compare and the rebase view have no tab; light the one they came from.
	active := a.view
	switch {
	case a.view == viewRebase && a.rb.fixup:
		active = viewStatus
	case a.view == viewRebase || a.view == viewCompare:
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
	h := styleHeader.Render("branchy") + " " + strings.Join(tabs, "")
	if a.repoLoaded {
		h += " " + a.repoSummary()
	}
	return h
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
