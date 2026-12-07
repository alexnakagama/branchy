package ui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// colGap separates the columns of a list row.
const colGap = 2

// col describes one column of a list. Widths are in terminal cells.
type col struct {
	width int  // the widest cell; 0 leaves the column out
	min   int  // narrowest useful width; 0 means it never shrinks
	right bool // align to the right
	flex  bool // also takes the cells no column needs
	drop  int  // 0 is never dropped; the highest is dropped first
}

// columns shares width cells among cols and returns the width of each, 0 for
// those left out. Columns are dropped until the narrowest layout fits, then
// grown towards their full width, the least droppable first. Compute it once
// per list so the rows line up.
func columns(width int, cols []col) []int {
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = c.width
		if c.min > 0 {
			widths[i] = min(c.width, c.min)
		}
	}
	used := func() int {
		n := -colGap
		for _, w := range widths {
			if w > 0 {
				n += w + colGap
			}
		}
		return max(n, 0)
	}
	for used() > width {
		worst := -1
		for i, c := range cols {
			if widths[i] > 0 && c.drop > 0 && (worst < 0 || c.drop > cols[worst].drop) {
				worst = i
			}
		}
		if worst < 0 {
			break // only essential columns left; the row is truncated
		}
		widths[worst] = 0
	}

	order := make([]int, len(cols))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cols[a].drop - cols[b].drop })
	spare := width - used()
	for _, i := range order {
		if widths[i] > 0 && spare > 0 {
			grow := min(cols[i].width-widths[i], spare)
			widths[i] += grow
			spare -= grow
		}
	}
	for i, c := range cols {
		if c.flex && widths[i] > 0 && spare > 0 {
			widths[i] += spare
			break
		}
	}
	return widths
}

// joinCells lays one row out in the widths columns returned. Cells may be
// styled; text from git must already be sanitized.
func joinCells(widths []int, cols []col, cells ...string) string {
	parts := make([]string, 0, len(cells))
	for i, cell := range cells {
		w := widths[i]
		if w == 0 {
			continue
		}
		cell = fit(cell, w)
		pad := strings.Repeat(" ", max(w-ansi.StringWidth(cell), 0))
		if cols[i].right {
			parts = append(parts, pad+cell)
		} else {
			parts = append(parts, cell+pad)
		}
	}
	return strings.Join(parts, strings.Repeat(" ", colGap))
}

// widest is the width of the widest cell among n rows.
func widest(n int, cell func(i int) string) int {
	w := 0
	for i := range n {
		w = max(w, ansi.StringWidth(cell(i)))
	}
	return w
}

// fitPath draws a path in w cells with its directory dimmed. A path that is too
// long loses the front of the directory, and always keeps a mark of it: a
// nested file must not read like one at the root.
func fitPath(path string, w int) string {
	cut := strings.LastIndexByte(strings.TrimSuffix(path, "/"), '/') + 1
	dir, base := path[:cut], path[cut:]
	if dir != "" && ansi.StringWidth(path) > w {
		dir = shortDir(dir, w-ansi.StringWidth(base))
	}
	if dir != "" {
		dir = styleDim.Render(dir)
	}
	return fit(dir+base, w)
}

// shortDir is the end of dir behind an ellipsis, in at most w cells, or the
// ellipsis alone.
func shortDir(dir string, w int) string {
	full := ansi.StringWidth(dir)
	// A wide rune on the cut can leave a cell too many: cut further.
	for n := max(full-w+1, 1); n < full; n++ {
		if s := ansi.TruncateLeft(dir, n, "…"); ansi.StringWidth(s) <= w {
			return s
		}
	}
	return "…"
}
