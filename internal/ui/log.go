package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// graphMark starts the list id of a row that only joins commits. No commit id
// starts with it.
const graphMark = "|"

// maxChips caps the refs drawn on a row; a release commit can carry hundreds of
// tags.
const maxChips = 6

// minGraph is what the graph keeps however narrow the pane is.
const minGraph = 6

type logView struct {
	list   listModel
	rows   []git.GraphRow
	cols   []col     // measured by set
	loaded time.Time // ages are relative to it
	patch  bool      // show the full patch instead of only the stat
	// all is the scope asked for with `a`; shownAll is the scope of rows, which
	// the title shows. They differ while loading, and after a failed load.
	all, shownAll bool
	seq           int                // generation of the latest load (loadLog)
	cancel        context.CancelFunc // stops that load's git process
}

func (v *logView) set(rows []git.GraphRow) {
	v.rows = rows
	ids := make([]string, len(rows))
	labels := make([]string, len(rows))
	for i, r := range rows {
		if !r.IsCommit {
			ids[i] = graphMark + strconv.Itoa(i)
			continue
		}
		c := r.Commit
		ids[i], labels[i] = c.Hash, c.Short+" "+c.Subject+" "+c.Author
		for _, ref := range r.Refs {
			labels[i] += " " + ref.Name
		}
	}
	v.list.skip = func(i int) bool { return strings.HasPrefix(v.list.ids[i], graphMark) }
	v.list.set(ids, labels)
	v.loaded = time.Now()

	// width is the widest cell of a column that only commit rows fill.
	width := func(cell func(r git.GraphRow) string) int {
		return widest(len(rows), func(i int) string {
			if !rows[i].IsCommit {
				return ""
			}
			return cell(rows[i])
		})
	}
	v.cols = []col{
		{width: widest(len(rows), func(i int) string { return sanitize(rows[i].Graph) })},
		{width: width(func(r git.GraphRow) string { return sanitize(r.Commit.Short) })},
		{width: width(subjectCell), min: 16, flex: true},
		{width: width(func(r git.GraphRow) string { return initials(r.Commit.Author) }), right: true, drop: 1},
		{width: width(func(r git.GraphRow) string { return commitAge(r.Commit, v.loaded) }), right: true, drop: 2},
	}
}

// commitAge is how long ago c was made, "" when git gave it no date.
func commitAge(c git.Commit, now time.Time) string {
	if c.Date.IsZero() {
		return ""
	}
	return relSince(c.Date, now)
}

// subjectCell is a commit's chips and subject at their full width.
func subjectCell(r git.GraphRow) string {
	if chips := refChips(r.Refs); chips != "" {
		return chips + " " + sanitize(r.Commit.Subject)
	}
	return sanitize(r.Commit.Subject)
}

// refChips draws the refs of a commit. The icon tells the kinds apart without
// color.
func refChips(refs []git.Ref) string {
	var chips []string
	for i, ref := range refs {
		if i == maxChips {
			chips = append(chips, styleDim.Render("+"+strconv.Itoa(len(refs)-i)))
			break
		}
		icon, style := icons.branch, styleRefLocal
		switch ref.Kind {
		case git.RefHead:
			icon, style = icons.current, styleRefHead
		case git.RefRemote:
			icon, style = icons.remote, styleRefRemote
		case git.RefTag:
			icon, style = icons.tag, styleRefTag
		}
		chips = append(chips, style.Render("["+icon+" "+sanitize(ref.Name)+"]"))
	}
	return strings.Join(chips, " ")
}

// graphCell draws git's graph characters in at most w cells, each in the color
// of its lane. Lanes are two columns apart.
func graphCell(graph string, w int) string {
	var b strings.Builder
	column := 0
	// Cut before coloring: a very wide graph costs only what is shown.
	for _, r := range fit(sanitize(graph), w) {
		if r == ' ' || r == '…' {
			b.WriteRune(r)
		} else {
			b.WriteString(laneStyle(column / 2).Render(string(r)))
		}
		column++
	}
	return b.String()
}

func (v *logView) selected() (git.Commit, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.rows) {
		return v.rows[i].Commit, true
	}
	return git.Commit{}, false
}

// title names the view and the scope of what it lists.
func (v *logView) title() string {
	if v.shownAll {
		return "Log · all"
	}
	return "Log · HEAD"
}

func (v *logView) render(w int) string {
	if len(v.rows) == 0 {
		what := "No commits on HEAD."
		if v.shownAll {
			what = "No commits yet."
		}
		return emptyState(icons.commit, what, "Commit something first.", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	// The graph gets at most a third of the pane (12 cells if that is more),
	// and on a narrow one leaves room for the hash and the subject.
	cols := slices.Clone(v.cols)
	spare := w - cols[1].width - 2*colGap - cols[2].min
	cols[0].width = min(cols[0].width, max(12, w/3), max(spare, minGraph))
	widths := columns(w, cols)
	// What shows of the subject column: the row is cut at the pane's edge.
	shown := min(widths[2], w-widths[0]-widths[1]-2*colGap)
	return v.list.render(w, func(i int) string {
		r := v.rows[i]
		graph := graphCell(r.Graph, widths[0])
		if !r.IsCommit {
			return graph
		}
		c := r.Commit
		subject := sanitize(c.Subject)
		if chips := refChips(r.Refs); chips != "" {
			// The chips take what the subject leaves, and at least half.
			room := max(shown-ansi.StringWidth(subject)-1, shown/2)
			subject = fit(chips, room) + " " + subject
		}
		return joinCells(widths, cols, graph, styleDim.Render(sanitize(c.Short)), subject,
			styleCyan.Render(initials(c.Author)), styleDim.Render(commitAge(c, v.loaded)))
	})
}

// initials abbreviates an author to the first letter of the first and last
// name.
func initials(author string) string {
	words := strings.Fields(sanitize(author))
	if len(words) == 0 {
		return ""
	}
	out := []rune(words[0])[:1]
	if len(words) > 1 {
		out = append(out, []rune(words[len(words)-1])[0])
	}
	return strings.ToUpper(string(out))
}

func (a *App) logDetail() (string, string, detailLoader) {
	c, ok := a.lg.selected()
	if !ok {
		return "", "", nil
	}
	g, patch := a.git, a.lg.patch
	key := "log:" + c.Hash
	if patch {
		key += ":patch"
	}
	return key, sanitize(c.Short), loadCommit(g, c.Hash, patch)
}

func (a *App) logKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, kStageAll) {
		a.lg.all = !a.lg.all
		a.err, a.info = "", ""
		return a.loadLog()
	}
	c, ok := a.lg.selected()
	switch {
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kEnter):
		a.lg.patch = !a.lg.patch
		return a.syncDetail(true)
	case key.Matches(msg, kCopy):
		// OSC 52: the terminal sets the clipboard and sends no answer.
		a.err, a.info = "", "copied "+sanitize(c.Short)
		return tea.SetClipboard(c.Hash)
	case key.Matches(msg, kNew):
		return a.branchAt(sanitize(c.Short)+" ("+clip(sanitize(c.Subject), 60)+")", c.Hash, "")
	}
	return a.navigate(msg)
}
