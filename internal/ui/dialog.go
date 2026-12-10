package ui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// dialogFrame draws a dialog with content w cells wide: the title on a rounded
// border in the color of its kind, and the key footer inside.
func dialogFrame(title string, k components.Kind, body, footer string, w int) string {
	c := colAccent
	switch k {
	case components.KindWarn:
		c = colYellow
	case components.KindDanger:
		c = colRed
	}
	edge := lipgloss.NewStyle().Foreground(c)
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(c).BorderTop(false).Padding(1, 2)
	// Two cells of padding and one of border on each side.
	outer := w + 6
	content := lipgloss.JoinVertical(lipgloss.Left, body, "", styleDim.Render(fit(footer, w)))
	return paneTop(edge.Bold(true).Render(sanitize(title)), outer, edge, false) + "\n" + box.Width(outer).Render(content)
}

// dialogBody is the structured content of a confirm: blocks drawn top to
// bottom with a blank line between them.
type dialogBody []dialogBlock

// dialogBlock is either fixed, drawn whole, or a list that is cut to the rows
// left over.
type dialogBlock struct {
	fixed func(w int) []string
	// optional is a fixed block that only repeats the text, dropped when the
	// screen is too short for everything.
	optional bool
	heading  string
	n        int // items the list can show
	total    int // items there are, when more than n
	// items renders the first n items of a list.
	items func(n, w int) []string
	// counted says the heading gives the total, so a list with a single row
	// shows an item instead of "… N more". Unless it is also later, it gets
	// that row even on a screen with none to spare.
	counted bool
	// later is a list that gets two rows once the others have two each, and
	// more only once they are whole.
	later bool
}

// want is the rows a list takes when nothing is cut.
func (b dialogBlock) want() int {
	if b.total > b.n {
		return b.n + 1
	}
	return b.n
}

// dialogFile is a changed file listed in a dialog.
type dialogFile struct {
	Path     string
	Add, Del int
	Binary   bool
	// Conflict is an unmerged file, which has no line counts.
	Conflict bool
}

// dText is a paragraph, wrapped to the dialog and never cut.
func dText(s string) dialogBlock {
	s = sanitizeBlock(s)
	return dialogBlock{fixed: func(w int) []string { return strings.Split(ansi.Wrap(s, w, ""), "\n") }}
}

// dCard is a set of aligned key/value rows.
func dCard(rows ...kvRow) dialogBlock {
	return dialogBlock{optional: true, fixed: func(w int) []string { return kvBlock(rows, w) }}
}

// dPills is a row of labels, wrapped between pills.
func dPills(labels ...string) dialogBlock {
	return dialogBlock{fixed: func(w int) []string {
		var out []string
		line := ""
		for _, l := range labels {
			p := fit(pill(sanitize(l), styleBadgeWT, styleChipWT, styleChipEdgeWT), w)
			switch {
			case line == "":
				line = p
			case displayWidth(line)+1+displayWidth(p) <= w:
				line += " " + p
			default:
				out = append(out, line)
				line = p
			}
		}
		return append(out, line)
	}}
}

// dCommits lists commits under a heading.
func dCommits(heading string, cs []git.Commit) dialogBlock {
	return dialogBlock{heading: heading, n: len(cs), items: func(n, w int) []string {
		out := make([]string, n)
		for i, c := range cs[:n] {
			out[i] = commitLine(c, w)
		}
		return out
	}}
}

// dList lists names under an optional heading.
func dList(heading string, names []string) dialogBlock {
	return dialogBlock{heading: heading, n: len(names), items: func(n, w int) []string {
		out := make([]string, n)
		for i, s := range names[:n] {
			out[i] = fit("  "+cutMiddle(sanitize(s), w-2), w)
		}
		return out
	}}
}

// cutMiddle cuts s to w cells keeping both ends, since names often differ only
// at one of them.
func cutMiddle(s string, w int) string {
	full := ansi.StringWidth(s)
	if full <= w || w < 3 {
		return fit(s, w)
	}
	head := (w - 1) / 3
	return fit(ansi.Truncate(s, head, "")+ansi.TruncateLeft(s, full-(w-1-head), "…"), w)
}

// dFiles lists files with their line counts under a heading.
func dFiles(heading string, fs []dialogFile) dialogBlock {
	return dialogBlock{heading: heading, n: len(fs), items: func(n, w int) []string {
		out := make([]string, n)
		for i, f := range fs[:n] {
			stat := numstat(f.Add, f.Del)
			switch {
			case f.Conflict:
				stat = styleRed.Render("conflicted")
			case f.Binary:
				stat = styleDim.Render("binary")
			}
			path := fitPath(sanitize(f.Path), max(w-displayWidth(stat)-2, 1))
			out[i] = fit(path+"  "+stat, w)
		}
		return out
	}}
}

// commitLine is "● short subject", cut to w cells.
func commitLine(c git.Commit, w int) string {
	return fit(styleYellow.Render("● "+sanitize(c.Short))+" "+sanitize(c.Subject), w)
}

// numstat is the "+N −N" of a changed file.
func numstat(add, del int) string {
	return styleGreen.Render(fmt.Sprintf("+%d", add)) + " " + styleRed.Render(fmt.Sprintf("−%d", del))
}

// render draws the body w cells wide. Lists are cut so that the whole fits in
// h rows, ending in "… N more"; the other blocks always show, even if they
// alone are taller than h, except the optional ones. A screen too short for
// every list gets no blank lines, and a list with no row left keeps its
// heading.
func (b dialogBody) render(w, h int) string {
	var fixed [][]string
	var kept dialogBody
	used, wanted, spare := 0, 0, 0
	for _, blk := range b {
		var lines []string
		switch {
		case blk.fixed != nil:
			lines = blk.fixed(w)
			used += len(lines)
			if blk.optional {
				spare += len(lines)
			}
		default:
			if blk.heading != "" {
				used++
			}
			wanted += blk.want()
		}
		fixed = append(fixed, lines)
	}
	if used+min(wanted, len(b)) > h && spare > 0 {
		used -= spare
		var rest [][]string
		for i, blk := range b {
			if !blk.optional {
				kept, rest = append(kept, blk), append(rest, fixed[i])
			}
		}
		b, fixed = kept, rest
	}
	gap := max(len(b)-1, 0)
	if used+gap+min(wanted, len(b)) > h {
		gap = 0
	}

	// One row at a time to each list in turn, so the earlier ones get the odd
	// row and none starves the others.
	rows := make([]int, len(b))
	// waiting says whether a list that is not later still has under n rows, or
	// is not whole.
	waiting := func(n int) bool {
		for i, blk := range b {
			if !blk.later && rows[i] < min(blk.want(), n) {
				return true
			}
		}
		return false
	}
	for left := h - used - gap; left > 0 && wanted > 0; {
		for i, blk := range b {
			need := 2
			if rows[i] >= 2 {
				need = math.MaxInt // the others must be whole
			}
			if left > 0 && rows[i] < blk.want() && !(blk.later && waiting(need)) {
				rows[i]++
				left--
				wanted--
			}
		}
	}

	var out []string
	for i, blk := range b {
		if i > 0 && gap > 0 {
			out = append(out, "")
		}
		if blk.fixed != nil {
			out = append(out, fixed[i]...)
			continue
		}
		if blk.heading != "" {
			out = append(out, styleSection.Render(fit(sanitize(blk.heading), w)))
		}
		n := rows[i]
		if blk.counted && !blk.later {
			n = max(n, min(blk.n, 1))
		}
		more := func(shown int) string {
			return styleDim.Render(fit(fmt.Sprintf("… %d more", max(blk.total, blk.n)-shown), w))
		}
		switch {
		case n >= blk.want():
			out = append(out, blk.items(blk.n, w)...)
			if blk.total > blk.n {
				out = append(out, more(blk.n))
			}
		case n == 1 && blk.counted:
			out = append(out, blk.items(1, w)...)
		case n > 0:
			// The last row says what was left out.
			out = append(out, blk.items(n-1, w)...)
			out = append(out, more(n-1))
		}
	}
	return strings.Join(out, "\n")
}
