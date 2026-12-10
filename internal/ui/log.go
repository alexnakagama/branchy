package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// graphMark starts the list id of a row that only joins commits. No commit id
// starts with it.
const graphMark = "|"

// dayMark starts the list id of a day separator, which is no commit either.
const dayMark = "~"

// maxAuthor caps the author column.
const maxAuthor = 16

// logRow is a row of the list: one of git's graph rows, with its box-drawing
// glyphs, or a day separator (day set, not a commit) over the commit after it.
type logRow struct {
	git.GraphRow
	glyphs string
	day    string
}

// maxChips caps the refs drawn on a row; a release commit can carry hundreds of
// tags.
const maxChips = 6

// minGraph is what the graph keeps however narrow the pane is.
const minGraph = 6

type logView struct {
	list   listModel
	rows   []logRow
	cols   []col     // measured by set
	loaded time.Time // ages are relative to it
	patch  bool      // show the full patch instead of only the stat
	// all is the scope asked for with `a`; shownAll is the scope of rows, which
	// the title shows. They differ while loading, and after a failed load.
	all, shownAll bool
	// query is the history search asked for, as typed ("" for none), and
	// shownQuery the one rows came from. searching is set while one runs.
	query, shownQuery string
	searching         bool
	// searchHead is HEAD's commit id when the search on screen ran.
	searchHead string
	// pending is a commit to select once the load in flight lands: a jump from
	// a tag whose commit was outside the loaded scope.
	pending string
	seq     int                // generation of the latest load (loadLog)
	cancel  context.CancelFunc // stops that load's git process
	// filesSeq is the generation of the latest `L` (pickCommitFile).
	filesSeq int
}

func (v *logView) set(rows []git.GraphRow) {
	v.loaded = time.Now()
	graphs := make([]string, len(rows))
	dots := make([]rune, len(rows))
	for i, r := range rows {
		graphs[i] = r.Graph
		if !r.IsCommit {
			continue
		}
		dots[i] = '●'
		if r.Parents > 1 {
			dots[i] = '○'
		}
		for _, ref := range r.Refs {
			if ref.Kind == git.RefHead {
				dots[i] = '◉'
			}
		}
	}
	glyphs := boxGraph(graphs, dots)

	// A separator goes before the first commit of each day strictly earlier
	// than the last separator's, so history out of order can't make it flicker.
	var last time.Time
	v.rows = v.rows[:0]
	for i, r := range rows {
		if r.IsCommit && !r.Commit.Date.IsZero() {
			d := r.Commit.Date.In(v.loaded.Location())
			day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
			if last.IsZero() || day.Before(last) {
				last = day
				v.rows = append(v.rows, logRow{
					GraphRow: git.GraphRow{Graph: lanesOnly(r.Graph)},
					glyphs:   lanesOnly(r.Graph),
					day:      dayLabel(d, v.loaded),
				})
			}
		}
		v.rows = append(v.rows, logRow{GraphRow: r, glyphs: glyphs[i]})
	}

	ids := make([]string, len(v.rows))
	labels := make([]string, len(v.rows))
	for i, r := range v.rows {
		switch {
		case r.day != "":
			ids[i] = dayMark + strconv.Itoa(i)
		case !r.IsCommit:
			ids[i] = graphMark + strconv.Itoa(i)
		default:
			c := r.Commit
			ids[i], labels[i] = c.Hash, c.Short+" "+c.Subject+" "+c.Author
			for _, ref := range r.Refs {
				labels[i] += " " + ref.Name
			}
		}
	}
	v.list.keepColors = true
	v.list.skip = func(i int) bool {
		return strings.HasPrefix(v.list.ids[i], graphMark) || strings.HasPrefix(v.list.ids[i], dayMark)
	}
	v.list.set(ids, labels)

	// width is the widest cell of a column that only commit rows fill.
	width := func(cell func(r logRow) string) int {
		return widest(len(v.rows), func(i int) string {
			if !v.rows[i].IsCommit {
				return ""
			}
			return cell(v.rows[i])
		})
	}
	v.cols = []col{
		{width: widest(len(v.rows), func(i int) string { return v.rows[i].glyphs })},
		{width: width(func(r logRow) string { return sanitize(r.Commit.Short) })},
		{width: width(func(r logRow) string { return subjectCell(r.GraphRow) }), min: 16, flex: true},
		{width: width(func(r logRow) string { return shortName(r.Commit.Author) }), right: true, drop: 2},
		{width: width(func(r logRow) string { return commitAge(r.Commit, v.loaded) }), right: true, drop: 1},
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

// refChips draws the refs of a commit as pills, or as [bracketed] names without
// colors. The icon tells the kinds apart without color.
func refChips(refs []git.Ref) string { return refChipsFit(refs, -1) }

// refChipsFit is refChips in at most w cells (any width when w < 0). A chip that
// doesn't fit has its name cut, so the pill always closes; what comes after it
// is left out.
func refChipsFit(refs []git.Ref, w int) string {
	var b strings.Builder
	left := w
	for i, ref := range refs {
		gap := ""
		if i > 0 {
			gap = " "
			if refs[i-1].Kind == git.RefHead && !monochrome {
				// The blue HEAD pill sits against the next one without this.
				gap = "  "
			}
		}
		if i == maxChips {
			b.WriteString(gap + styleDim.Render("+"+strconv.Itoa(len(refs)-i)))
			break
		}
		name := sanitize(ref.Name)
		chip := refChip(ref, name)
		if w >= 0 {
			if cw := len(gap) + ansi.StringWidth(chip); cw > left {
				room := left - (cw - ansi.StringWidth(name))
				if room >= 3 {
					b.WriteString(gap + refChip(ref, fit(name, room)))
				}
				break
			}
			left -= len(gap) + ansi.StringWidth(chip)
		}
		b.WriteString(gap + chip)
	}
	return b.String()
}

// refChip draws one ref around name.
func refChip(ref git.Ref, name string) string {
	icon, style, body, edge := icons.branch, styleRefLocal, styleChipLocal, styleChipEdgeLocal
	switch ref.Kind {
	case git.RefHead:
		icon, style, body, edge = icons.current, styleRefHead, styleChipHead, styleChipEdgeHead
	case git.RefRemote:
		icon, style, body, edge = icons.remote, styleRefRemote, styleChipRemote, styleChipEdgeRemote
	case git.RefTag:
		icon, style, body, edge = icons.tag, styleRefTag, styleChipTag, styleChipEdgeTag
	}
	return pill(icon+" "+name, style, body, edge)
}

// pill draws label as a filled pill, or as [label] in plain without colors.
func pill(label string, plain, body, edge lipgloss.Style) string {
	if monochrome {
		return plain.Render("[" + label + "]")
	}
	return edge.Render(icons.pillLeft) + body.Render(label) + edge.Render(icons.pillRight)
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

// selectedRow is the row of the selected commit, which knows its parents.
func (v *logView) selectedRow() (logRow, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.rows) && v.rows[i].IsCommit {
		return v.rows[i], true
	}
	return logRow{}, false
}

// head is the id of the commit HEAD points at, if it is among the loaded rows.
// Search results need not include it, so there it comes with the load.
func (v *logView) head() (string, bool) {
	if v.shownQuery != "" {
		return v.searchHead, v.searchHead != ""
	}
	for _, r := range v.rows {
		for _, ref := range r.Refs {
			if r.IsCommit && ref.Kind == git.RefHead {
				return r.Commit.Hash, true
			}
		}
	}
	return "", false
}

// maxQueryTitle caps the search in the title, so the count after it shows.
const maxQueryTitle = 30

// title names the view and the scope of what it lists. For a search it also
// gives the number of matches, which the other lists get from leftTitle.
func (v *logView) title() string {
	name := "Log · HEAD"
	if v.shownAll {
		name = "Log · all"
	}
	if v.shownQuery == "" {
		return name
	}
	matches := "no matches"
	switch n := v.commits(); {
	case n >= logLimit:
		matches = strconv.Itoa(logLimit) + "+"
	case n > 0:
		matches = strconv.Itoa(n)
	}
	return name + ` · search "` + clip(sanitize(v.shownQuery), maxQueryTitle) + `" · ` + matches
}

// commits counts the rows that are commits.
func (v *logView) commits() int {
	n := 0
	for _, r := range v.rows {
		if r.IsCommit {
			n++
		}
	}
	return n
}

func (v *logView) render(w int) string {
	if len(v.rows) == 0 {
		if v.shownQuery != "" {
			hint := "Press a to search all history."
			if v.shownAll {
				hint = "Try other terms."
			}
			return emptyState(icons.commit, "No matching commits.", hint, w, v.list.height)
		}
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
		graph := graphCell(r.glyphs, widths[0])
		if r.day != "" {
			// A search has no graph, so no gutter either.
			if widths[0] == 0 {
				return sectionRule(r.day, -1, w)
			}
			pad := strings.Repeat(" ", max(widths[0]-ansi.StringWidth(graph), 0)+colGap)
			return graph + pad + sectionRule(r.day, -1, w-widths[0]-colGap)
		}
		if !r.IsCommit {
			return graph
		}
		c := r.Commit
		subject := sanitize(c.Subject)
		if chips := refChips(r.Refs); chips != "" {
			// The chips take what the subject leaves, and at least half.
			room := max(shown-ansi.StringWidth(subject)-1, shown/2)
			subject = refChipsFit(r.Refs, room) + " " + subject
		}
		return joinCells(widths, cols, graph, styleDim.Render(sanitize(c.Short)), subject,
			styleDim.Render(shortName(c.Author)), styleDim.Render(commitAge(c, v.loaded)))
	})
}

// shortName is the first word of an author's name, cut to maxAuthor cells.
func shortName(author string) string {
	words := strings.Fields(sanitize(author))
	if len(words) == 0 {
		return ""
	}
	return fit(words[0], maxAuthor)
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
	switch {
	case key.Matches(msg, kSearch):
		return a.openLogSearch()
	// A local filter is the first thing esc clears (navigate).
	case key.Matches(msg, kEsc) && a.lg.list.filter == "" && a.lg.inSearch():
		return a.searchLog("")
	}
	c, ok := a.lg.selected()
	switch {
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kFileLog):
		return a.pickCommitFile(c.Hash)
	case key.Matches(msg, kEnter):
		a.lg.patch = !a.lg.patch
		return a.syncDetail(true)
	case key.Matches(msg, kCopy):
		// OSC 52: the terminal sets the clipboard and sends no answer.
		a.err, a.info = "", "copied "+sanitize(c.Short)
		return tea.SetClipboard(c.Hash)
	case key.Matches(msg, kTag):
		return a.openTagCreate(c.Hash, c.Short)
	case key.Matches(msg, kRevert):
		return a.logAct(kindRevert)
	case key.Matches(msg, kPick):
		return a.logAct(kindPick)
	case key.Matches(msg, kReset):
		return a.logReset()
	case key.Matches(msg, kCheckoutDetached):
		return a.logCheckout()
	case key.Matches(msg, kNew):
		return a.branchAt(sanitize(c.Short)+" ("+clip(sanitize(c.Subject), 60)+")", c.Hash, "")
	}
	return a.navigate(msg)
}
