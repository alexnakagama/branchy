package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// maxDeleted caps how many deleted branches are remembered per session.
const maxDeleted = 50

// deletedBranch is a branch deleted from branchy in this session. Hash is the
// full id of the commit it pointed at.
type deletedBranch struct {
	Name, Hash string
	When       time.Time
}

// recordDeleted remembers branches that were really deleted, newest first.
func (a *App) recordDeleted(cands []git.Candidate) {
	if len(cands) == 0 {
		return
	}
	now := time.Now()
	// Later candidates were deleted later, so they go first.
	for _, c := range cands {
		a.rl.deleted = append([]deletedBranch{{Name: c.Name, Hash: c.Hash, When: now}}, a.rl.deleted...)
	}
	if len(a.rl.deleted) > maxDeleted {
		a.rl.deleted = a.rl.deleted[:maxDeleted]
	}
	a.rl.set(a.rl.entries)
}

// reflogRow is one row of the view: a day separator, a branch deleted this
// session, or a reflog entry. Exactly one of the three is set.
type reflogRow struct {
	day     string
	deleted *deletedBranch
	entry   *git.ReflogEntry
}

func (r reflogRow) hash() string {
	if r.deleted != nil {
		return r.deleted.Hash
	}
	return r.entry.Hash
}

type reflogView struct {
	list    listModel
	entries []git.ReflogEntry
	// deleted are the branches deleted in this session, newest first. They
	// live in memory only: branchy writes nothing to .git.
	deleted []deletedBranch
	rows    []reflogRow
	cols    []col     // measured by set
	loaded  time.Time // ages are relative to it
	patch   bool      // show the full patch instead of only the stat
}

func (v *reflogView) set(entries []git.ReflogEntry) {
	v.entries = entries
	v.loaded = time.Now()
	var items []reflogRow
	var itemIDs, itemLabels []string
	var dates []time.Time
	for i := range v.deleted {
		d := &v.deleted[i]
		items = append(items, reflogRow{deleted: d})
		itemIDs = append(itemIDs, fmt.Sprintf("d:%s#%d", d.Hash, i))
		itemLabels = append(itemLabels, "deleted "+d.Name+" "+shortHash(d.Hash))
		dates = append(dates, d.When)
	}
	// The same commit shows up many times in a reflog; number the repeats so
	// ids stay unique and the selection survives a refresh.
	seen := map[string]int{}
	for i := range entries {
		e := &entries[i]
		items = append(items, reflogRow{entry: e})
		itemIDs = append(itemIDs, fmt.Sprintf("r:%s#%d", e.Hash, seen[e.Hash]))
		seen[e.Hash]++
		itemLabels = append(itemLabels, e.Short+" "+e.Action+" "+e.Message)
		dates = append(dates, e.Date)
	}
	v.rows = v.rows[:0]
	var ids, labels []string
	for i, day := range reflogBreaks(dates, len(v.deleted), v.loaded) {
		if day != "" {
			ids = append(ids, dayMark+strconv.Itoa(len(v.rows)))
			labels = append(labels, "")
			v.rows = append(v.rows, reflogRow{day: day})
		}
		v.rows = append(v.rows, items[i])
		ids, labels = append(ids, itemIDs[i]), append(labels, itemLabels[i])
	}
	v.list.skip = func(i int) bool { return strings.HasPrefix(v.list.ids[i], dayMark) }
	v.list.set(ids, labels)
	n := len(entries)
	v.cols = []col{
		{width: 1},
		{width: widest(n, func(i int) string { return sanitize(entries[i].Short) })},
		{width: widest(n, func(i int) string { return reflogText(entries[i]) }), min: 24, flex: true},
		{width: widest(n, func(i int) string { return relSince(entries[i].Date, v.loaded) }), right: true, drop: 1},
	}
}

// reflogBreaks is dayBreaks over a list of two blocks, each newest first: the
// n deleted branches, then the entries, which can be newer than all of them.
func reflogBreaks(dates []time.Time, n int, now time.Time) []string {
	top, rest := dayBreaks(dates[:n], now), dayBreaks(dates[n:], now)
	var last string
	for _, day := range top {
		if day != "" {
			last = day
		}
	}
	for i, day := range rest {
		if day != "" {
			// No second heading when the entries start on the same day.
			if day == last {
				rest[i] = ""
			}
			break
		}
	}
	return append(top, rest...)
}

func reflogText(e git.ReflogEntry) string {
	if e.Action == "" {
		return sanitize(e.Message)
	}
	return actionPill(e.Action) + " " + sanitize(e.Message)
}

// actionPill draws a reflog action as a chip colored by what it did, going by
// its first word ("commit (amend)", "pull --rebase (start)"). An action of no
// known kind is dim text.
func actionPill(action string) string {
	if action == "" {
		return ""
	}
	verb, _, _ := strings.Cut(action, " ")
	label := sanitize(action)
	switch verb {
	case "commit", "amend":
		return pill(label, styleRefLocal, styleChipLocal, styleChipEdgeLocal)
	case "checkout":
		return pill(label, styleRefHead, styleChipHead, styleChipEdgeHead)
	case "merge", "pull", "cherry-pick":
		return pill(label, styleBadgeMerged, styleChipMerged, styleChipEdgeMerged)
	case "rebase":
		return pill(label, styleBadgeWT, styleChipWT, styleChipEdgeWT)
	case "reset":
		return pill(label, styleBadgeGone, styleChipGone, styleChipEdgeGone)
	}
	return styleDim.Render(label + ":")
}

func (v *reflogView) selected() (reflogRow, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.rows) {
		return v.rows[i], true
	}
	return reflogRow{}, false
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func (v *reflogView) render(w int) string {
	if len(v.rows) == 0 {
		return emptyState(icons.history, "No reflog entries.", "", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		r := v.rows[i]
		if r.day != "" {
			return sectionRule(r.day, -1, w)
		}
		// A deleted branch spans the columns of the entries below.
		if d := r.deleted; d != nil {
			return styleRed.Render(icons.deleted) + "  " +
				pill("deleted", styleBadgeGone, styleChipGone, styleChipEdgeGone) + " " +
				styleGreen.Render(sanitize(d.Name)) + " " + styleYellow.Render(shortHash(d.Hash))
		}
		e := r.entry
		return joinCells(widths, v.cols, styleDim.Render(icons.commit), styleYellow.Render(sanitize(e.Short)),
			reflogText(*e), ageStyle(e.Date, v.loaded).Render(relSince(e.Date, v.loaded)))
	})
}

// rowLabel names a row in prompts and confirmations.
func rowLabel(r reflogRow) string {
	if d := r.deleted; d != nil {
		return fmt.Sprintf("deleted branch %s (%s)", sanitize(d.Name), shortHash(d.Hash))
	}
	e := r.entry
	msg := sanitize(e.Message)
	if rs := []rune(msg); len(rs) > 60 {
		msg = string(rs[:60]) + "…"
	}
	if e.Action == "" {
		return fmt.Sprintf("%s (%s)", sanitize(e.Short), msg)
	}
	return fmt.Sprintf("%s (%s: %s)", sanitize(e.Short), sanitize(e.Action), msg)
}

func (a *App) reflogDetail() (string, string, detailLoader) {
	r, ok := a.rl.selected()
	if !ok {
		return "", "", nil
	}
	g, patch, hash := a.git, a.rl.patch, r.hash()
	key := "reflog:" + hash
	if patch {
		key += ":patch"
	}
	title := shortHash(hash)
	if r.deleted != nil {
		title = "deleted " + sanitize(r.deleted.Name) + " " + title
	}
	return key, title, loadCommit(g, hash, patch)
}

func (a *App) reflogKey(msg tea.KeyPressMsg) tea.Cmd {
	r, ok := a.rl.selected()
	switch {
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kEnter):
		a.rl.patch = !a.rl.patch
		return a.syncDetail(true)
	case key.Matches(msg, kNew):
		return a.branchAtRow(r)
	case key.Matches(msg, kReset):
		return a.resetToRow(r)
	}
	return a.navigate(msg)
}

// branchAtRow is branchAt for a reflog row; a deleted branch keeps its name.
func (a *App) branchAtRow(r reflogRow) tea.Cmd {
	initial := ""
	if r.deleted != nil {
		initial = r.deleted.Name
	}
	return a.branchAt(rowLabel(r), r.hash(), initial)
}

// branchAt asks for a name, then creates a branch at the commit without
// switching to it. Nothing that exists changes, so there is no confirm. label
// names the commit in the prompt and must be sanitized; hash is the full id.
func (a *App) branchAt(label, hash, initial string) tea.Cmd {
	return a.openPrompt("New branch at "+label, initial, validateName, func(name string) tea.Cmd {
		return a.mutate("create "+sanitize(name), localTimeout, func(ctx context.Context) error {
			return a.git.CreateBranchAt(ctx, name, hash)
		})
	})
}

// resetToRow resets the current branch to a reflog entry after a confirm. The
// refusals use the loaded state; internal/git checks them again. The HEAD
// that is on screen is captured now, so the reset is refused if it moved.
func (a *App) resetToRow(r reflogRow) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	switch {
	case r.entry == nil:
		a.err = "reset needs a reflog entry; press n to restore a deleted branch"
	case !a.repoLoaded || len(a.rl.entries) == 0:
		a.err = "state is still loading"
	case a.op != git.OpNone:
		a.err = fmt.Sprintf("a %s is in progress: finish or abort it first", a.op)
	case a.repo.Detached:
		a.err = "HEAD is detached: switch to a branch first"
	case a.repo.Initial:
		a.err = "needs at least one commit"
	case r.entry.Hash == a.rl.entries[0].Hash:
		a.info = "already there"
	default:
		branch, want, target := a.repo.Branch, a.rl.entries[0].Hash, r.entry.Hash
		text := fmt.Sprintf("Reset %s to %s?\nCommits after it leave the branch; they stay in the reflog.\nUncommitted changes are kept; git refuses if the reset would overwrite them.", sanitize(branch), rowLabel(r))
		return a.confirm(text, true, func() tea.Cmd {
			return a.mutate("reset "+sanitize(branch), localTimeout, func(ctx context.Context) error {
				return a.git.ResetKeep(ctx, branch, want, target)
			})
		})
	}
	return nil
}
