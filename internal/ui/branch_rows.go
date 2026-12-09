package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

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

// badges are the markers that follow a branch name.
func (v *branchesView) badges(b git.Branch) string {
	var s string
	if b.Gone {
		s += styleBadgeGone.Render(" gone")
	}
	if v.isMerged(b) {
		s += styleBadgeMerged.Render(" merged")
	}
	if b.Elsewhere() {
		s += styleBadgeWT.Render(" wt")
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
		{width: widest(n, func(i int) string { return trackCell(v.branches[i].Ahead, v.branches[i].Behind) }), drop: 1},
		{width: widest(n, func(i int) string { return v.age(v.branches[i]) }), drop: 2},
		{width: widest(n, func(i int) string { return sanitize(v.branches[i].Subject) }), min: 12, drop: 3, flex: true},
	}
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
		}
		return strings.TrimRight(joinCells(widths, v.cols, icon, name+badges,
			trackCell(b.Ahead, b.Behind), styleDim.Render(v.age(b)), styleDim.Render(sanitize(b.Subject))), " ")
	})
}
