package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// tooSmall reports whether the terminal is below the supported size.
func (a *App) tooSmall() bool {
	return a.width > 0 && (a.width < minWidth || a.height < minHeight)
}

// bannerText is the warning shown under the header, if any.
func (a *App) bannerText() string { return bannerFor(a.repo, a.op) }

// geometry computes pane sizes from the window size.
func (a *App) geometry() (leftW, rightW, bodyH int) {
	bodyH = a.height - 3 // header + footer (2)
	if a.bannerText() != "" {
		bodyH--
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
	leftW, rightW, bodyH := a.geometry()
	listH := bodyH - 3 // borders + title row
	a.br.list.setHeight(listH)
	a.st.list.setHeight(listH)
	a.lg.list.setHeight(listH)
	a.sh.list.setHeight(listH)
	a.rl.list.setHeight(listH)
	a.wt.list.setHeight(listH)
	a.cv.list.setHeight(listH - len(a.cv.header()))
	a.rb.list.setHeight(listH - len(a.rb.header()))
	a.dt.resize(rightW-2, listH)
	_ = leftW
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
	return v
}

func (a *App) render() string {
	leftW, rightW, bodyH := a.geometry()
	parts := []string{a.header()}
	if b := a.bannerText(); b != "" {
		parts = append(parts, styleBanner.Render(padTo(fit(b, a.width), a.width)))
	}

	var body string
	switch {
	case a.modal != nil:
		body = lipgloss.Place(a.width, bodyH, lipgloss.Center, lipgloss.Center, a.modalView(bodyH))
	case a.help:
		body = lipgloss.Place(a.width, bodyH, lipgloss.Center, lipgloss.Center,
			theme.Box.Render(helpText+"\n\n"+styleDim.Render("press any key to close")))
	default:
		left := pane(a.leftTitle(), a.leftBody(leftW-2), leftW, bodyH, !a.detailFocus)
		right := pane(sanitize(a.dt.title)+a.hunkTitle(), a.dt.vp.View(), rightW, bodyH, a.detailFocus)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	parts = append(parts, body, a.statusLine(), a.hintLine())
	return strings.Join(parts, "\n")
}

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
			tabs[i] = styleTabOn.Render(tabs[i])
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
	s := styleBold.Render(sanitize(name))
	if r.Upstream != "" {
		s += styleDim.Render(" → "+sanitize(r.Upstream)) + trackText(r.Ahead, r.Behind)
	}
	return s
}

func (a *App) statusLine() string {
	var s string
	switch {
	case a.busy != "":
		s = a.spin.View() + " " + styleBold.Render(sanitize(a.busy)) + "…"
	case a.err != "":
		s = styleErr.Render(a.err)
	case a.info != "":
		s = styleInfo.Render(sanitize(a.info))
	}
	return fit(s, a.width)
}

func (a *App) hintLine() string {
	var s string
	switch a.view {
	case viewBranches:
		s = "enter switch  n new  R ren  d del  m merge  b rebase  c clean  w tree"
	case viewStatus:
		s = "space stage  a all  x discard  c commit  A amend  s stash  tab hunks"
		if e, ok := a.st.selected(); ok && e.sec == secConflict {
			s = "O ours  T theirs  e edit  space resolved  c commit  s stash"
		}
		if e, ok := a.st.selected(); ok && e.sec == secStaged {
			s = "space unstage  c commit  A amend  M fixup  s stash  tab hunks"
		}
		if a.detailFocus {
			s = "n/N hunk  space stage/unstage hunk  x discard hunk  j/k scroll  tab files"
		}
	case viewStash:
		s = "enter apply  o pop  d drop  s stash"
	case viewReflog:
		s = "enter patch/stat  n branch here  R reset here"
	case viewWorktrees:
		s = "d remove  c prune"
	case viewCompare:
		s = "j/k file  t base/HEAD  esc back"
	case viewRebase:
		if a.rb.fixup {
			return styleDim.Render(fit("j/k commit  tab diff  enter fold into it  esc back", a.width))
		}
		// No filter, fetch or pull here: those letters edit the plan.
		return styleDim.Render(fit("p pick  s squash  f fixup  d drop  r reword  J/K move  enter run  esc back", a.width))
	default:
		s = "enter patch/stat"
	}
	return styleDim.Render(fit(opHints(a.op)+s+"  / filter  f p P  ? help  q quit", a.width))
}

func (a *App) leftTitle() string {
	l := a.list()
	var name string
	switch a.view {
	case viewStatus:
		name = "Changes"
	case viewLog:
		name = "Commits"
	case viewStash:
		name = "Stashes"
	case viewReflog:
		name = "Reflog"
	case viewWorktrees:
		name = "Worktrees"
	case viewCompare:
		name = "Changed files"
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
		return styleBold.Render("/ " + sanitize(l.filter) + "▏")
	case l.filter != "":
		return styleBold.Render(name) + styleDim.Render(" (filter: "+sanitize(l.filter)+")")
	}
	return styleBold.Render(name) + styleDim.Render(fmt.Sprintf(" (%d)", len(l.ids)))
}

func (a *App) leftBody(w int) string {
	switch a.view {
	case viewStatus:
		return a.st.render(w)
	case viewLog:
		return a.lg.render(w)
	case viewStash:
		return a.sh.render(w)
	case viewReflog:
		return a.rl.render(w)
	case viewWorktrees:
		return a.wt.render(w)
	case viewCompare:
		return a.cv.render(w)
	case viewRebase:
		return a.rb.render(w)
	}
	return a.br.render(w)
}

// pane draws a bordered pane with a title row, exactly w x h cells.
func pane(title, content string, w, h int, focused bool) string {
	inner := w - 2
	style := stylePane
	if focused {
		style = stylePaneOn
	}
	body := fit(title, inner) + "\n" + content
	return style.Width(w).Height(h).Render(body)
}

// trackText renders " ↑1 ↓2".
func trackText(ahead, behind int) string {
	var s string
	if ahead > 0 {
		s += styleGreen.Render(fmt.Sprintf(" ↑%d", ahead))
	}
	if behind > 0 {
		s += styleYellow.Render(fmt.Sprintf(" ↓%d", behind))
	}
	return s
}
