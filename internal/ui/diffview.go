package ui

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
)

// The diff renderer: git's unified format drawn with line numbers, tinted
// added and removed lines, syntax colors, highlights on changed words and one
// header bar per file. Anything it does not recognise (a stat block, a combined diff) passes
// through colored line by line.

// gutter says which line-number columns a diff pane has room for.
type gutter int

const (
	gutterNone gutter = iota
	gutterNew         // the new file's numbers only
	gutterBoth        // old and new
)

func gutterMode(width int) gutter {
	switch {
	case width >= 80:
		return gutterBoth
	case width >= 50:
		return gutterNew
	}
	return gutterNone
}

// truncatedLine is the line capLines ends a cut diff with.
const truncatedLine = "… output truncated"

type diffRenderer struct {
	src    []string
	rows   []string
	rowOf  []int
	width  int // <= 0: unknown, nothing is padded or cut
	mode   gutter
	digits int  // width of one line-number column
	split  bool // old and new side by side

	addWord, delWord, num painter
	// The painters of context, added and removed lines, one per token class;
	// tokNone is the color of the line itself.
	ctxTok, addTok, delTok [tokCount]painter

	path     string                  // of the file being drawn
	lexers   map[string]chroma.Lexer // by file name: matching one is slow
	deadline time.Time               // when lexing stops, set by the first hunk lexed
}

// painter is a style reduced to the escape sequences around its text. A diff
// has thousands of rows, too many to run lipgloss on each.
type painter struct{ open, close string }

func newPainter(s lipgloss.Style) painter {
	open, end, _ := strings.Cut(s.Render("\x00"), "\x00")
	return painter{open, end}
}

// tokenPainters are the painters of a line in style base: base itself for
// plain text, its foreground replaced for every token class.
func tokenPainters(base lipgloss.Style, plain painter) (out [tokCount]painter) {
	out[tokNone] = plain
	if !syntaxOn || plainDiffs {
		return out
	}
	for c := tokNone + 1; c < tokCount; c++ {
		out[c] = newPainter(base.Foreground(syntaxFg[c]))
	}
	return out
}

func (p painter) paint(sb *strings.Builder, text string) {
	if text == "" {
		return
	}
	sb.WriteString(p.open)
	sb.WriteString(text)
	sb.WriteString(p.close)
}

// renderDiff draws text, which must already be sanitized (sanitizeBlock), for
// a pane width cells wide. rowOf maps every line index of text to the row that
// shows it: file header lines collapse into one row, so the two differ. With
// split, hunks are drawn side by side and the two lines of a pair share a row,
// so rowOf does not always rise.
func renderDiff(text string, width int, split bool) (rows []string, rowOf []int) {
	src := splitLines(text)
	r := &diffRenderer{
		src:   src,
		rows:  make([]string, 0, len(src)),
		rowOf: make([]int, len(src)),
		width: width, mode: gutterMode(width), digits: numberWidth(src),
		ctxTok:  tokenPainters(lipgloss.NewStyle(), painter{}),
		addTok:  tokenPainters(styleAddLine, newPainter(styleAddLine)),
		delTok:  tokenPainters(styleDelLine, newPainter(styleDelLine)),
		addWord: newPainter(styleAddWord), delWord: newPainter(styleDelWord),
		num:   newPainter(styleGutter),
		split: split && width > 0,
	}
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i], "diff --git "):
			i = r.file(i)
		case hasPrefix(src[i], "diff --cc ", "diff --combined "):
			i = r.combined(i)
		default:
			r.emit(i, colorStat(src[i]))
			i++
		}
	}
	return r.rows, r.rowOf
}

// emit adds one row showing source line i.
func (r *diffRenderer) emit(i int, row string) {
	r.rowOf[i] = len(r.rows)
	r.rows = append(r.rows, row)
}

var (
	// statFileRe is a diffstat file line: " path | 12 +++---".
	statFileRe = regexp.MustCompile(`^( .* \| +\d+ )(\+*)(-*)$`)
	// statTotalRe is the line closing a diffstat: " 2 files changed, ...".
	statTotalRe = regexp.MustCompile(`^( \d+ files? changed)(, \d+ insertions?\(\+\))?(, \d+ deletions?\(-\))?$`)
)

// colorStat colors a diffstat line: the file count cyan, insertions green,
// deletions red. Any other line is left to colorLine.
func colorStat(l string) string {
	paint := func(s lipgloss.Style, text string) string {
		if text == "" {
			return ""
		}
		return s.Render(text)
	}
	if m := statFileRe.FindStringSubmatch(l); m != nil {
		return m[1] + paint(styleGreen, m[2]) + paint(styleRed, m[3])
	}
	if m := statTotalRe.FindStringSubmatch(l); m != nil {
		out := styleCyan.Render(m[1])
		for i, s := range []lipgloss.Style{styleGreen, styleRed} {
			if part, ok := strings.CutPrefix(m[i+2], ", "); ok {
				out += ", " + s.Render(part)
			}
		}
		return out
	}
	return colorLine(l)
}

// colorLine colors a line that is not part of a plain unified diff.
func colorLine(l string) string {
	switch {
	case hasPrefix(l, "+++ ", "--- ", "diff ", "index "):
		return styleBold.Render(l)
	case strings.HasPrefix(l, "@@"):
		return styleCyan.Render(l)
	case strings.HasPrefix(l, "+"):
		return styleGreen.Render(l)
	case strings.HasPrefix(l, "-"):
		return styleRed.Render(l)
	}
	return l
}

// combined passes a merge's combined diff through, up to the next plain diff.
func (r *diffRenderer) combined(i int) int {
	for {
		r.emit(i, colorLine(r.src[i]))
		i++
		if i >= len(r.src) || strings.HasPrefix(r.src[i], "diff --git ") {
			return i
		}
	}
}

// file draws the diff of one file, starting at its `diff --git` line: the
// header bar, then the hunks. It returns the index of the first line after it.
func (r *diffRenderer) file(i int) int {
	bar := len(r.rows)
	r.rows = append(r.rows, "")
	h, i := r.fileHeader(i, bar)
	r.path = h.file.Path
	for i < len(r.src) {
		oldN, oldLen, newN, newLen, ok := parseHunkHeader(r.src[i])
		if !ok {
			break
		}
		r.emit(i, r.cut(styleCyan.Render(r.src[i])))
		i = r.hunk(i+1, &h, oldN, oldLen, newN, newLen)
	}
	h.partial = i < len(r.src) && r.src[i] == truncatedLine
	r.rows[bar] = r.headerBar(h)
	return i
}

// body is what a hunk line says after its sign.
func body(l string) string {
	if l == "" {
		return ""
	}
	return l[1:]
}

func sign(l string) byte {
	if l == "" {
		return ' ' // a blank context line
	}
	return l[0]
}

// hunk draws the lines of a hunk. As in git.ParsePatch the counts of the `@@`
// line say where it ends, so content that looks like a header is content.
func (r *diffRenderer) hunk(i int, h *fileHead, oldN, oldLeft, newN, newLeft int) int {
	start, end := i, i
lines:
	for end < len(r.src) {
		l := r.src[end]
		if l == truncatedLine {
			break
		}
		switch c := sign(l); {
		case c == '\\':
		case c == ' ' && oldLeft > 0 && newLeft > 0:
			oldLeft--
			newLeft--
		case c == '-' && oldLeft > 0:
			oldLeft--
		case c == '+' && newLeft > 0:
			newLeft--
		default:
			break lines
		}
		end++
	}
	marks := r.pairs(start, end)
	toks := r.highlight(start, end)
	if r.split {
		r.hunkSplit(start, end, oldN, newN, h, marks, toks)
		return end
	}
	for i = start; i < end; i++ {
		l := r.src[i]
		switch sign(l) {
		case '+':
			h.added++
			r.emit(i, r.tinted(0, newN, l, marks[i-start], toks[i-start], &r.addTok, r.addWord))
			newN++
		case '-':
			h.deleted++
			r.emit(i, r.tinted(oldN, 0, l, marks[i-start], toks[i-start], &r.delTok, r.delWord))
			oldN++
		case '\\':
			r.emit(i, r.cut(r.numbers(0, 0)+styleDim.Render(l)))
		default:
			r.emit(i, r.context(oldN, newN, l, toks[i-start]))
			oldN++
			newN++
		}
	}
	return end
}

// highlight lexes the hunk lines in [start,end). The result is indexed from
// start, with nil for every line that gets no token colors.
func (r *diffRenderer) highlight(start, end int) [][]tokSpan {
	if lx := r.lexer(); lx != nil {
		if r.deadline.IsZero() {
			r.deadline = time.Now().Add(syntaxBudget)
		}
		if toks := highlightWithin(lx, r.src[start:end], r.deadline); toks != nil {
			return toks
		}
	}
	return make([][]tokSpan, end-start)
}

// lexer is that of the file being drawn, nil for no highlighting. It is only
// looked up for a hunk, and not once the time for lexing is over.
func (r *diffRenderer) lexer() chroma.Lexer {
	if !syntaxOn || plainDiffs || late(r.deadline) {
		return nil
	}
	name := filepath.Base(r.path)
	lx, ok := r.lexers[name]
	if !ok {
		if r.lexers == nil {
			r.lexers = make(map[string]chroma.Lexer)
		}
		lx = lexerFor(r.path)
		r.lexers[name] = lx
	}
	return lx
}

// pairs finds the changed words of the hunk lines in [start,end): the i-th
// line of a run of `-` lines is compared with the i-th line of the run of `+`
// lines right after it. The result is indexed from start.
func (r *diffRenderer) pairs(start, end int) [][]span {
	marks := make([][]span, end-start)
	run := func(i int, c byte) (idx []int, next int) {
		for ; i < end; i++ {
			switch sign(r.src[i]) {
			case c:
				idx = append(idx, i)
			case '\\': // "No newline at end of file" does not end a run
			default:
				return idx, i
			}
		}
		return idx, i
	}
	for i := start; i < end; {
		if sign(r.src[i]) != '-' {
			i++
			continue
		}
		dels, next := run(i, '-')
		adds, next := run(next, '+')
		for k := range min(len(dels), len(adds)) {
			d, a := dels[k], adds[k]
			marks[d-start], marks[a-start] = wordDiff(body(r.src[d]), body(r.src[a]))
		}
		i = next
	}
	return marks
}
