package ui

import (
	"strconv"
	"strings"
)

// The split layout of a hunk: the old file on the left, the new one on the
// right, each with its own line numbers. Both sides are equally wide; a pane of
// even width has one spare cell at the right edge.

// sideWidth is the room each side of a split row gets.
func (r *diffRenderer) sideWidth() int { return max((r.width-1)/2, 1) }

// hunkSplit draws the hunk lines in [start,end). Context lines show on both
// sides; in a change block the i-th `-` line sits beside the i-th `+` line, the
// pairing of pairs. marks and toks are indexed from start.
func (r *diffRenderer) hunkSplit(start, end, oldN, newN int, h *fileHead, marks [][]span, toks [][]tokSpan) {
	width := r.sideWidth()
	filler := styleDim.Render(strings.Repeat("╱", width))
	divider := styleDim.Render("│")
	spare := strings.Repeat(" ", max(r.width-2*width-1, 0))
	join := func(left, right string) string { return left + divider + right + spare }
	// `\ No newline` lines inside a change block follow it, across both sides.
	var notes []int
	note := func(i int) { r.emit(i, r.cut(styleDim.Render(r.src[i]))) }
	run := func(i int, c byte) (idx []int, next int) {
		for ; i < end; i++ {
			switch sign(r.src[i]) {
			case c:
				idx = append(idx, i)
			case '\\':
				notes = append(notes, i)
			default:
				return idx, i
			}
		}
		return idx, i
	}
	for i := start; i < end; {
		switch l := r.src[i]; sign(l) {
		case '-', '+':
			dels, next := run(i, '-')
			adds, next := run(next, '+')
			for k := range max(len(dels), len(adds)) {
				left, right := filler, filler
				var lines []int
				if k < len(dels) {
					d := dels[k]
					left = r.side(oldN, r.src[d], marks[d-start], toks[d-start], &r.delTok, r.delWord, width)
					lines = append(lines, d)
					h.deleted++
					oldN++
				}
				if k < len(adds) {
					a := adds[k]
					right = r.side(newN, r.src[a], marks[a-start], toks[a-start], &r.addTok, r.addWord, width)
					lines = append(lines, a)
					h.added++
					newN++
				}
				r.emitAt(join(left, right), lines...)
			}
			for _, n := range notes {
				note(n)
			}
			notes = notes[:0]
			i = next
		case '\\':
			note(i)
			i++
		default:
			left := r.side(oldN, l, nil, toks[i-start], &r.ctxTok, painter{}, width)
			right := r.side(newN, l, nil, toks[i-start], &r.ctxTok, painter{}, width)
			r.emitAt(join(left, right), i)
			oldN++
			newN++
			i++
		}
	}
}

// emitAt adds one row showing all of the source lines.
func (r *diffRenderer) emitAt(row string, lines ...int) {
	for _, i := range lines {
		r.rowOf[i] = len(r.rows)
	}
	r.rows = append(r.rows, row)
}

// side draws one half of a split row, exactly width cells: line number n, then
// the line painted as tinted does it.
func (r *diffRenderer) side(n int, l string, marks []span, toks []tokSpan, line *[tokCount]painter, word painter, width int) string {
	num := strconv.Itoa(n)
	num = strings.Repeat(" ", max(r.digits-len(num), 0)) + num + " "
	var sb strings.Builder
	r.num.paint(&sb, num)
	room := max(width-len(num), 1) // a split pane is never this narrow
	text, kept := cutCells(l, room)
	pad := strings.Repeat(" ", max(room-cellWidth(text), 0))
	paintSpans(&sb, text, kept, pad, marks, toks, line, word)
	return sb.String()
}
