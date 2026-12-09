package ui

import (
	"strings"
	"time"
)

// boxGraph rewrites git's ASCII graph into box-drawing glyphs, one rune for one
// rune, so the width (and the lane color, column/2) of every cell is unchanged.
// dot[i] is the commit glyph of row i (0 for a row that only joins commits).
//
// A fork `|\ ` above a lane at the third cell becomes `├─╮`, and a merge-in
// `|/ ` below a lane there becomes `├─╯` (git trims the trailing space, so the
// row may grow by that one cell). Every other diagonal falls back to
// `╲` or `╱`: git still does the layout, this only swaps glyphs.
func boxGraph(graphs []string, dot []rune) []string {
	rows := make([][]rune, len(graphs))
	for i, g := range graphs {
		rows[i] = []rune(sanitize(g))
	}
	lane := func(i, c int) bool {
		if i < 0 || i >= len(rows) || c < 0 || c >= len(rows[i]) {
			return false
		}
		return rows[i][c] == '|' || rows[i][c] == '*'
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		// git trims trailing spaces, so a fork at the end of a row has no cell
		// for its `╮`: take one. The row below (or above) has a lane there, so
		// the widest row, and the layout, stay as they were.
		res := make([]rune, len(row)+1)
		for c, r := range row {
			switch r {
			case '|':
				res[c] = '│'
			case '-', '_':
				res[c] = '─'
			case '*':
				res[c] = '●'
				if i < len(dot) && dot[i] != 0 {
					res[c] = dot[i]
				}
			case '\\':
				res[c] = '╲'
			case '/':
				res[c] = '╱'
			default:
				res[c] = r
			}
		}
		for c, r := range row {
			if (r != '\\' && r != '/') || c == 0 || row[c-1] != '|' {
				continue
			}
			if c+1 < len(row) && row[c+1] != ' ' {
				continue
			}
			switch {
			case r == '\\' && lane(i+1, c+1):
				res[c-1], res[c], res[c+1] = '├', '─', '╮'
			case r == '/' && lane(i-1, c+1):
				res[c-1], res[c], res[c+1] = '├', '─', '╯'
			}
		}
		out[i] = string(res[:len(row)])
		if len(row) > 0 && (res[len(row)] != 0) {
			out[i] = string(res)
		}
	}
	return out
}

// lanesOnly is a graph reduced to its vertical lanes, for a row that carries no
// commit: `*` and `|` become `│`, everything else a space.
func lanesOnly(graph string) string {
	return strings.Map(func(r rune) rune {
		if r == '*' || r == '|' {
			return '│'
		}
		return ' '
	}, sanitize(graph))
}

// dayLabel names the local day of t as seen from now: Today, Yesterday, the
// weekday within the last week, then `Jan 2` (this year) or `Jan 2, 2006`.
func dayLabel(t, now time.Time) string {
	t, now = t.In(now.Location()), now.In(now.Location())
	day := func(x time.Time) time.Time {
		return time.Date(x.Year(), x.Month(), x.Day(), 12, 0, 0, 0, x.Location())
	}
	days := int(day(now).Sub(day(t)).Hours() / 24)
	switch {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Weekday().String()
	case t.Year() == now.Year():
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2, 2006")
}
