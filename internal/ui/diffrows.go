package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Laying out one row of a diff: the gutter, the tint and the cut.

// numbers is the line-number gutter; 0 leaves a column blank.
func (r *diffRenderer) numbers(oldN, newN int) string {
	if r.mode == gutterNone {
		return ""
	}
	col := func(n int) string {
		s := ""
		if n > 0 {
			s = strconv.Itoa(n)
		}
		return strings.Repeat(" ", max(r.digits-len(s), 0)) + s + " "
	}
	text := col(newN)
	if r.mode == gutterBoth {
		text = col(oldN) + text
	}
	var sb strings.Builder
	r.num.paint(&sb, text)
	return sb.String()
}

// textWidth is the room left for a line beside the gutter, 0 for unbounded.
func (r *diffRenderer) textWidth() int {
	if r.width <= 0 {
		return 0
	}
	cols := 0
	switch r.mode {
	case gutterNew:
		cols = 1
	case gutterBoth:
		cols = 2
	}
	return max(r.width-cols*(r.digits+1), 1)
}

// tinted draws an added or removed line: tinted to the edge of the pane, its
// code tokens in their colors and the changed words in the stronger one. marks
// and toks are ranges of the text after the sign.
func (r *diffRenderer) tinted(oldN, newN int, l string, marks []span, toks []tokSpan, line *[tokCount]painter, word painter) string {
	width := r.textWidth()
	text, kept := cutCells(l, width)
	pad := ""
	if n := width - cellWidth(text); n > 0 {
		pad = strings.Repeat(" ", n)
	}
	var sb strings.Builder
	sb.WriteString(r.numbers(oldN, newN))
	paintSpans(&sb, text, kept, pad, marks, toks, line, word)
	return sb.String()
}

// context draws an unchanged line: its code tokens in their colors, no tint.
func (r *diffRenderer) context(oldN, newN int, l string, toks []tokSpan) string {
	text, kept := cutCells(l, r.textWidth())
	var sb strings.Builder
	sb.WriteString(r.numbers(oldN, newN))
	paintSpans(&sb, text, kept, "", nil, toks, &r.ctxTok, painter{})
	return sb.String()
}

// paintSpans writes a hunk line followed by pad. marks and toks are ordered
// ranges of the body, one byte after the sign; where both cover a byte the mark
// wins. Only the first kept bytes of text are the line (the rest is the cut
// marker), so every range stops there. All other bytes take line[tokNone].
func paintSpans(sb *strings.Builder, text string, kept int, pad string, marks []span, toks []tokSpan, line *[tokCount]painter, word painter) {
	at := 0
	for at < kept {
		for len(marks) > 0 && marks[0].end+1 <= at {
			marks = marks[1:]
		}
		for len(toks) > 0 && toks[0].end+1 <= at {
			toks = toks[1:]
		}
		// p paints from at up to end, the next place where anything changes.
		p, end := line[tokNone], kept
		if len(toks) > 0 {
			if from := toks[0].start + 1; from > at {
				end = min(end, from)
			} else {
				p, end = line[toks[0].class], min(end, toks[0].end+1)
			}
		}
		if len(marks) > 0 {
			if from := marks[0].start + 1; from > at {
				end = min(end, from)
			} else {
				p, end = word, min(kept, marks[0].end+1)
			}
		}
		if p == line[tokNone] && end == kept {
			break // joined with the cut marker and the padding below
		}
		p.paint(sb, text[at:end])
		at = end
	}
	line[tokNone].paint(sb, text[at:]+pad)
}

// cutCells cuts a plain line to width cells, marking a cut with "…". kept is
// how many bytes of s survive; width <= 0 keeps everything.
func cutCells(s string, width int) (text string, kept int) {
	// A string is never wider than it is long, so most need no measuring.
	if width <= 0 || len(s) <= width {
		return s, len(s)
	}
	if isASCII(s) { // sanitized, so every byte is one cell
		return s[:width-1] + "…", width - 1
	}
	if ansi.StringWidth(s) <= width {
		return s, len(s)
	}
	head := ansi.Truncate(s, width-1, "")
	return head + "…", len(head)
}

// cellWidth is ansi.StringWidth with a shortcut for the common plain line.
func cellWidth(s string) int {
	if isASCII(s) {
		return len(s)
	}
	return ansi.StringWidth(s)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// cut keeps a styled row inside the pane.
func (r *diffRenderer) cut(s string) string {
	if r.width <= 0 {
		return s
	}
	return fit(s, r.width)
}

// numberWidth is the width of a line-number column: enough for the largest
// number any hunk reaches, and at least 3.
func numberWidth(src []string) int {
	top := 0
	for _, l := range src {
		if oldN, oldLen, newN, newLen, ok := parseHunkHeader(l); ok {
			top = max(top, oldN+oldLen, newN+newLen)
		}
	}
	return max(len(fmt.Sprint(top)), 3)
}
