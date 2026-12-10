package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// Blame mode of the file history view: the whole width shows the file at one
// commit, each line with the commit that last changed it.

// blameState is the blame mode of the file history view. It only turns on once
// a blame has loaded, and a failed load leaves what is on screen.
type blameState struct {
	on        bool
	rev, path string
	lines     []git.BlameLine
	rows      []string // drawn in the Cmd, one per line
	list      listModel
	seq       int // generation of the latest load
	want      int // the line to put the cursor on when the load lands, from 1
}

func (b *blameState) set(m blameMsg) {
	b.on, b.rev, b.path, b.lines, b.rows = true, m.rev, m.path, m.lines, m.rows
	ids := make([]string, len(m.lines))
	labels := make([]string, len(m.lines))
	for i, l := range m.lines {
		ids[i] = strconv.Itoa(i)
		labels[i] = sanitize(shortHash(l.Hash) + " " + l.Author + " " + l.Text)
	}
	b.list = listModel{height: b.list.height, keepColors: true}
	b.list.set(ids, labels)
	b.list.cursor = b.want - 1
	b.list.clamp()
}

func (b *blameState) selected() (git.BlameLine, bool) {
	if i := b.list.selected(); i >= 0 && i < len(b.lines) {
		return b.lines[i], true
	}
	return git.BlameLine{}, false
}

// title names the file and the revision blamed.
func (b *blameState) title() string {
	return "blame " + sanitize(b.path) + " @ " + sanitize(shortHash(b.rev))
}

func (b *blameState) render(w int) string {
	switch {
	case len(b.lines) == 0:
		return emptyState(icons.history, "The file is empty.", "", w, b.list.height)
	case len(b.list.idx) == 0:
		return noMatch(w, b.list.height)
	}
	return b.list.render(w, func(i int) string { return b.rows[i] })
}

const (
	// blameAuthor and blameAge are the widths of those columns of the gutter.
	blameAuthor = 10
	blameAge    = 13
	// noOlderVersion refuses `,` on a line with nothing before it.
	noOlderVersion = "no older version"
	// loadingBlame is the footer message while a blame is read.
	loadingBlame = "loading blame…"
	// maxBlameLine caps the bytes of a line that are drawn.
	maxBlameLine = 1000
)

// blameRows draws one row per line: the line number, then the commit, on the
// first line of each run of the same one, then the code. It is CPU-heavy on a
// big file, so it runs inside a Cmd.
func blameRows(path string, lines []git.BlameLine, now time.Time) []string {
	text := make([]string, len(lines)) // each behind the blank "sign" the highlighter expects
	for i, l := range lines {
		s := l.Text
		if len(s) > maxBlameLine {
			s = strings.ToValidUTF8(s[:maxBlameLine], "") + "…"
		}
		text[i] = " " + sanitizeBlock(s)
	}
	var toks [][]tokSpan
	if lx := lexerFor(path); lx != nil && !plainDiffs {
		toks = highlightWithin(lx, text, time.Now().Add(syntaxBudget))
	}
	paint := tokenPainters(lipgloss.NewStyle(), painter{})
	digits := 1
	if n := len(lines); n > 0 {
		digits = len(strconv.Itoa(lines[n-1].Line))
	}
	cell := func(s string, w int) string {
		s = ansi.Truncate(s, w, "…")
		return padTo(s, w)
	}
	hashW := 7
	blank := strings.Repeat(" ", hashW+blameAuthor+blameAge+2*colGap)
	rows := make([]string, len(lines))
	for i, l := range lines {
		var sb strings.Builder
		sb.WriteString(styleGutter.Render(fmt.Sprintf("%*d", digits, l.Line)) + " ")
		if i == 0 || lines[i-1].Hash != l.Hash {
			age := ""
			if !l.Date.IsZero() {
				age = relSince(l.Date, now)
			}
			gap := strings.Repeat(" ", colGap)
			sb.WriteString(styleYellow.Render(cell(shortHash(l.Hash), hashW)) + gap +
				styleDim.Render(cell(shortName(l.Author), blameAuthor)) + gap +
				styleDim.Render(cell(age, blameAge)))
		} else {
			sb.WriteString(blank)
		}
		sb.WriteString(" │")
		var spans []tokSpan
		if i < len(toks) {
			spans = toks[i]
		}
		paintSpans(&sb, text[i], len(text[i]), "", nil, spans, &paint, painter{})
		rows[i] = sb.String()
	}
	return rows
}

// loadBlame blames path as of rev in a Cmd (answered by blameMsg), with the
// cursor to go on line want.
func (a *App) loadBlame(rev, path string, want int) tea.Cmd {
	b := &a.fl.blame
	b.seq++
	b.want = want
	a.err, a.info = "", loadingBlame
	seq, g, ctx := b.seq, a.git, a.ctx
	return func() (msg tea.Msg) {
		m := blameMsg{seq: seq, rev: rev, path: path}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m.lines, m.err = g.Blame(c, rev, path)
		if m.err == nil {
			m.rows = blameRows(path, m.lines, time.Now())
		}
		return m
	}
}

// onBlame shows a finished blame, unless it was superseded or the view left.
func (a *App) onBlame(m blameMsg) tea.Cmd {
	if a.view != viewFileLog || m.seq != a.fl.blame.seq {
		return nil
	}
	a.info = ""
	// Swapping lists under a filter being typed would turn the rest of it into
	// commands.
	if a.list().filtering {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.fl.blame.set(m)
	a.detailFocus = false
	return a.syncDetail(true)
}

// startBlame blames the file as the selected commit left it.
func (a *App) startBlame() tea.Cmd {
	c, ok := a.fl.selected()
	if !ok {
		return nil
	}
	if c.Status == "D" {
		a.err, a.info = "the file is deleted in this commit", ""
		return nil
	}
	return a.loadBlame(c.Hash, c.Path, 1)
}

// leaveBlame goes back to the history, dropping any blame still loading.
func (a *App) leaveBlame() tea.Cmd {
	a.fl.blame.seq++
	a.fl.blame.on = false
	a.err, a.info = "", ""
	return a.syncDetail(true)
}

func (a *App) blameKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, kBlame), key.Matches(msg, kEsc) && a.fl.blame.list.filter == "":
		return a.leaveBlame()
	case key.Matches(msg, kEnter):
		return a.blameJump()
	case key.Matches(msg, kBlameParent):
		return a.blameParent()
	}
	return a.navigate(msg)
}

// blameJump goes back to the history with the commit of the selected line
// selected.
func (a *App) blameJump() tea.Cmd {
	l, ok := a.fl.blame.selected()
	if !ok {
		return nil
	}
	if !a.fl.list.selectID(l.Hash) {
		a.err, a.info = fmt.Sprintf("commit not in the last %d of this file", fileLogLimit), ""
		return nil
	}
	return a.leaveBlame()
}

// blameParent blames the file as it was before the commit of the selected line,
// to see past a change such as a reformat.
func (a *App) blameParent() tea.Cmd {
	l, ok := a.fl.blame.selected()
	if !ok {
		return nil
	}
	if l.PrevHash == "" {
		a.err, a.info = noOlderVersion, ""
		return nil
	}
	return a.loadBlame(l.PrevHash, l.PrevPath, l.OrigLine)
}
