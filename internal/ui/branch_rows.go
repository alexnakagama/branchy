package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

// The Branches list: local and remote branches under a heading each, in
// columns of icon, name with its badges, ahead/behind, age and subject.

// headingMark starts the list id of a heading; a branch's id is its ref.
const headingMark = "#"

// branchRow is a heading, or the branch at index branch.
type branchRow struct {
	heading string
	branch  int
	count   int // branches under a heading
}

// groupRows lists the branches under their headings, keeping their order. An
// empty group has no heading.
func groupRows(branches []git.Branch) []branchRow {
	var rows []branchRow
	for _, g := range []struct {
		name   string
		remote bool
	}{{"Local", false}, {"Remote", true}} {
		head := -1
		for i, b := range branches {
			if b.IsRemote() != g.remote {
				continue
			}
			if head < 0 {
				head = len(rows)
				rows = append(rows, branchRow{heading: g.name, branch: -1})
			}
			rows[head].count++
			rows = append(rows, branchRow{branch: i})
		}
	}
	return rows
}

// trackPills draws ahead and behind as pills: "↑2 ↓1".
func trackPills(ahead, behind int) string {
	var parts []string
	if ahead > 0 {
		parts = append(parts, pill(fmt.Sprintf("%s%d", icons.ahead, ahead), styleGreen, styleChipAhead, styleChipEdgeAhead))
	}
	if behind > 0 {
		parts = append(parts, pill(fmt.Sprintf("%s%d", icons.behind, behind), styleYellow, styleChipBehind, styleChipEdgeBehind))
	}
	return strings.Join(parts, " ")
}

// prPill draws a pull request as "#N" and its checks, colored by its state.
// Without colors the state is spelled out.
func prPill(pr forge.PR) string {
	state, plain, body, edge := "", styleGreen, styleChipPROpen, styleChipEdgePROpen
	switch {
	case pr.State == forge.Merged:
		state, plain, body, edge = "merged", stylePRMerged, styleChipPRMerged, styleChipEdgePRMerged
	case pr.State == forge.Closed:
		state, plain, body, edge = "closed", styleRed, styleChipPRClosed, styleChipEdgePRClosed
	case pr.Draft:
		state, plain, body, edge = "draft", styleDim, styleChipPRDraft, styleChipEdgePRDraft
	}
	label := fmt.Sprintf("#%d", pr.Number)
	if monochrome && state != "" {
		label += " " + state
	}
	switch pr.Checks {
	case forge.Pass:
		label += " " + icons.checkPass
	case forge.Fail:
		label += " " + icons.checkFail
	case forge.Pending:
		label += " " + icons.checkPending
	}
	return pill(label, plain, body, edge)
}

// prOf is the pull request of a local branch.
func (v *branchesView) prOf(b git.Branch) (forge.PR, bool) {
	if b.IsRemote() {
		return forge.PR{}, false
	}
	pr, ok := v.prs[b.Name]
	return pr, ok
}

// badges are the markers that follow a branch name.
func (v *branchesView) badges(b git.Branch) string {
	var s string
	if b.Gone {
		s += " " + pill("gone", styleBadgeGone, styleChipGone, styleChipEdgeGone)
	}
	if v.isMerged(b) {
		s += " " + pill("merged", styleBadgeMerged, styleChipMerged, styleChipEdgeMerged)
	}
	if b.Elsewhere() {
		s += " " + pill("wt", styleBadgeWT, styleChipWT, styleChipEdgeWT)
	}
	if pr, ok := v.prOf(b); ok {
		s += " " + prPill(pr)
	}
	return s
}

func (v *branchesView) age(b git.Branch) string {
	if b.Date.IsZero() {
		return ""
	}
	return relSince(b.Date, v.loaded)
}

// measure sizes the columns. It runs once per load: a frame draws only the
// rows on screen, however many branches there are.
func (v *branchesView) measure() {
	v.loaded = time.Now()
	n := len(v.branches)
	v.cols = []col{
		{width: 1},
		{width: widest(n, func(i int) string { return sanitize(v.branches[i].Name) + v.badges(v.branches[i]) }), min: 14},
		{width: widest(n, func(i int) string { return trackPills(v.branches[i].Ahead, v.branches[i].Behind) }), drop: 1},
		{width: widest(n, func(i int) string { return v.age(v.branches[i]) }), drop: 2},
		{width: widest(n, func(i int) string { return sanitize(v.branches[i].Subject) }), min: 12, drop: 3, flex: true},
	}
}

// prefWidth is the pane width that shows every column in full, with a
// subject of at least 24 cells: the widths of the other columns, the gaps and
// the pane's padding.
func (v *branchesView) prefWidth() int {
	n, w := 0, 0
	for _, c := range v.cols {
		switch {
		case c.flex:
			w += 24
		case c.width > 0:
			w += c.width
		default:
			continue
		}
		n++
	}
	if n == 0 {
		return 0
	}
	return w + colGap*(n-1) + 4
}

func (v *branchesView) render(w int) string {
	if len(v.branches) == 0 {
		return emptyState(icons.branch, "No branches yet.", "Commit something first.", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(pos int) string {
		r := v.rows[pos]
		if r.heading != "" {
			return sectionRule(r.heading, r.count, w)
		}
		b := v.branches[r.branch]
		icon, name := styleDim.Render(icons.branch), sanitize(b.Name)
		badges := v.badges(b)
		// A long name gives way to its badges.
		name = fit(name, max(widths[1]-ansi.StringWidth(badges), 1))
		switch {
		case b.Current:
			icon, name = styleGreen.Render(icons.current), styleGreen.Render(name)
		case b.IsRemote():
			icon, name = styleDim.Render(icons.remote), styleDim.Render(name)
		case v.isMerged(b):
			name = styleDim.Render(name)
		}
		return strings.TrimRight(joinCells(widths, v.cols, icon, name+badges,
			trackPills(b.Ahead, b.Behind), ageStyle(b.Date, v.loaded).Render(v.age(b)), styleDim.Render(sanitize(b.Subject))), " ")
	})
}

// ageStyle colors an age by freshness: under a day, up to 30 days, older. A
// zero time has no age to judge and gets the middle bucket.
func ageStyle(t, now time.Time) lipgloss.Style {
	if t.IsZero() {
		return styleAgeMid
	}
	switch d := now.Sub(t); {
	case d < 24*time.Hour:
		return styleAgeNew
	case d <= 30*24*time.Hour:
		return styleAgeMid
	}
	return styleAgeOld
}
