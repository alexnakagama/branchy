package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

// branchesView is the home view state.
type branchesView struct {
	list     listModel
	branches []git.Branch
	rows     []branchRow // what the list shows (branch_rows.go)
	cols     []col       // measured by set
	loaded   time.Time   // ages are relative to it
	head     string
	detached bool
	// base and merged drive the `merged` tag (see isMerged); twin is the
	// local branch that mirrors a remote base ("main" for origin/main).
	base   string
	merged map[string]bool
	twin   string
	// remotes are the configured remote names, for the `u` prompt.
	remotes []string
	// askRemote is set while a `P` push runs, which may need a remote chosen.
	askRemote bool
	// rebaseOnto is set while the fetch after a rejected push runs: the
	// upstream ref to offer a rebase onto when it ends. rejected is the branch
	// that push was of, until the rebase preview answers.
	rebaseOnto string
	rejected   string
	// prs maps a branch name to its pull request, as of the last load that
	// worked; prSeq is the generation of the latest load. forgeOff is set once
	// the forge turns out to be unavailable, so it isn't asked again.
	prs      map[string]forge.PR
	prSeq    int
	forgeOff bool
}

func (v *branchesView) set(m branchesMsg) {
	v.branches, v.head, v.detached = m.branches, m.head, m.detached
	v.base, v.merged, v.twin = m.base, m.merged, ""
	v.remotes = m.remotes
	for _, b := range m.branches {
		if b.IsRemote() && b.Ref == m.base {
			v.twin = b.Short
		}
	}
	v.rows = groupRows(m.branches)
	ids := make([]string, len(v.rows))
	labels := make([]string, len(v.rows))
	for i, r := range v.rows {
		if r.heading != "" {
			ids[i] = headingMark + r.heading
			continue
		}
		b := m.branches[r.branch]
		ids[i], labels[i] = b.Ref, b.Name
	}
	v.list.skip = func(i int) bool { return strings.HasPrefix(v.list.ids[i], headingMark) }
	v.list.set(ids, labels)
	v.measure()
}

func (v *branchesView) selected() (git.Branch, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.rows) {
		return v.branches[v.rows[i].branch], true
	}
	return git.Branch{}, false
}

// isMerged reports whether b gets the `merged` tag: a local branch, other
// than the checked-out one, the base and the base's twin, that is already
// merged into the base (ADR 0007 rule 3).
func (v *branchesView) isMerged(b git.Branch) bool {
	if b.IsRemote() || b.Current || !v.merged[b.Ref] || b.Ref == v.base {
		return false
	}
	return v.twin == "" || b.Name != v.twin
}

// baseName is the display name of a base ref ("origin/main").
func baseName(base string) string {
	if base == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(base, "refs/heads/"); ok {
		return rest
	}
	return strings.TrimPrefix(base, "refs/remotes/")
}

// trackBar draws ahead and behind as a bar of w cells, one cell per commit
// (scaled down when they don't fit) and followed by the counts. It is "" when
// both are 0, and text only without colors.
func trackBar(ahead, behind, w int) string {
	if ahead <= 0 && behind <= 0 {
		return ""
	}
	var parts []string
	if ahead > 0 {
		parts = append(parts, fmt.Sprintf("%d ahead", ahead))
	}
	if behind > 0 {
		parts = append(parts, fmt.Sprintf("%d behind", behind))
	}
	text := strings.Join(parts, " · ")
	if monochrome || w <= 0 {
		return text
	}
	a, b := ahead, behind
	if total := a + b; total > w {
		a, b = a*w/total, b*w/total
		if ahead > 0 && a == 0 {
			a = 1
		}
		if behind > 0 && b == 0 {
			b = 1
		}
		for a+b > w {
			if a >= b {
				a--
			} else {
				b--
			}
		}
	}
	bar := styleGreen.Render(strings.Repeat("█", a)) + styleYellow.Render(strings.Repeat("█", b)) +
		styleDim.Render(strings.Repeat("░", w-a-b))
	return bar + " " + text
}

// branchHead draws the card of a branch: its name as a pill, the upstream with
// a track bar, and the change totals against the base.
func branchHead(b git.Branch, base string, merged bool, stat *git.Comparison, latestTag string) func(width int) []string {
	return func(width int) []string {
		body, edge, plain := styleChipLocal, styleChipEdgeLocal, styleRefLocal
		if b.Current {
			body, edge, plain = styleChipHead, styleChipEdgeHead, styleRefHead
		}
		rows := []kvRow{{key: "branch", val: []piece{{b.Name, plain}, {b.Hash, styleYellow}}}}
		if b.Upstream != "" {
			up := []piece{{b.Upstream, styleRed}}
			if b.Gone {
				up = append(up, piece{"gone", styleRed})
			}
			rows = append(rows, kvRow{key: "upstream", val: up})
		}
		if !b.Date.IsZero() {
			rows = append(rows, kvRow{key: "latest", val: []piece{{relTime(b.Date) + " ·", styleDim}, {text: b.Subject}}})
		}
		if latestTag != "" {
			rows = append(rows, kvRow{key: "latest tag", val: []piece{{latestTag, styleYellow}}})
		}
		if stat != nil && stat.TotalFiles > 0 {
			rows = append(rows, kvRow{key: "changed", val: []piece{
				{fmt.Sprintf("+%d", stat.Added), styleGreen}, {fmt.Sprintf("−%d", stat.Deleted), styleRed},
				{fmt.Sprintf("across %d files", stat.TotalFiles), styleDim}}})
		}
		switch {
		case base != "" && merged:
			rows = append(rows, kv("merged into", base))
		case base != "":
			rows = append(rows, kv("base", base))
		}
		if b.Elsewhere() {
			rows = append(rows, kvRow{key: "worktree", val: []piece{{text: b.Worktree}}, path: true})
		}
		out := kvBlock(rows, width)
		if bar := trackBar(b.Ahead, b.Behind, 6); bar != "" && b.Upstream != "" {
			// Under the upstream value; the bar carries colors, so it skips kvBlock.
			line := strings.Repeat(" ", maxKeyWidth(rows)+2) + bar
			out = append(out[:2], append([]string{fit(line, width)}, out[2:]...)...)
		}
		// The name is a pill: kvBlock sanitizes pieces, so it is drawn here.
		name := pill(sanitize(b.Name), plain, body, edge)
		out[0] = fit(styleDim.Render(padTo("branch", maxKeyWidth(rows)))+"  "+name+" "+styleYellow.Render(sanitize(b.Hash)), width)
		return append(out, "")
	}
}

// prBlock draws the pull request of a branch, under its card.
func prBlock(pr forge.PR, width int) []string {
	state, style := "open", styleGreen
	switch {
	case pr.State == forge.Merged:
		state, style = "merged", stylePRMerged
	case pr.State == forge.Closed:
		state, style = "closed", styleRed
	case pr.Draft:
		state, style = "draft", styleDim
	}
	rows := []kvRow{
		{key: "pull request", val: []piece{{fmt.Sprintf("#%d %s", pr.Number, state), style}}},
		kv("title", pr.Title),
	}
	switch pr.Review {
	case "APPROVED":
		rows = append(rows, kvRow{key: "review", val: []piece{{"approved", styleGreen}}})
	case "CHANGES_REQUESTED":
		rows = append(rows, kvRow{key: "review", val: []piece{{"changes requested", styleRed}}})
	case "REVIEW_REQUIRED":
		rows = append(rows, kvRow{key: "review", val: []piece{{"review required", styleYellow}}})
	}
	switch pr.Checks {
	case forge.Pass:
		rows = append(rows, kvRow{key: "checks", val: []piece{{"passing", styleGreen}}})
	case forge.Fail:
		rows = append(rows, kvRow{key: "checks", val: []piece{{"failing", styleRed}}})
	case forge.Pending:
		rows = append(rows, kvRow{key: "checks", val: []piece{{"pending", styleYellow}}})
	}
	rows = append(rows, kv("url", pr.URL))
	return append(kvBlock(rows, width), "")
}

func maxKeyWidth(rows []kvRow) int {
	w := 0
	for _, r := range rows {
		w = max(w, displayWidth(r.key))
	}
	return w
}

// branchCommits draws commits under a section rule: a dim day label whenever
// the day changes, then one line per commit with a dot, the short hash, the
// subject, and the author and age at the right edge. Fields are sanitized.
func branchCommits(heading string, commits []git.Commit, now time.Time, width int) []string {
	out := []string{sectionRule(heading, len(commits), width)}
	var day string
	for _, c := range commits {
		if d := dayLabel(c.Date, now); d != day {
			day = d
			out = append(out, styleDim.Render(fit(day, width)))
		}
		left := "  " + styleYellow.Render("●") + " " + styleYellow.Render(sanitize(c.Short)) + " "
		right := styleDim.Render(shortName(c.Author)) + " " + ageStyle(c.Date, now).Render(relSince(c.Date, now))
		room := width - ansi.StringWidth(left) - ansi.StringWidth(right) - 1
		subject := sanitize(c.Subject)
		if room < 8 {
			// Too narrow for a right edge: the subject gets the line.
			out = append(out, fit(left+subject, width))
			continue
		}
		subject = fit(subject, room)
		pad := strings.Repeat(" ", max(room-ansi.StringWidth(subject), 0)+1)
		out = append(out, left+subject+pad+right)
	}
	return out
}

// branchDetail shows the selected branch's summary and its commits: those in
// HEAD..branch, or the recent history when there are none.
func (a *App) branchDetail() (string, string, detailLoader) {
	b, ok := a.br.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	head := a.br.head
	baseRef := a.br.base
	base, merged := baseName(baseRef), a.br.isMerged(b)
	// The tags are part of the key: tagging a commit changes the latest tag
	// of the branches that contain it, though no branch moved.
	key := fmt.Sprintf("branch:%s@%s/%s/%s/%t/%s", b.Ref, b.Hash, head, base, merged, a.tg.stamp())
	if b.Elsewhere() {
		key += "/" + b.Worktree
	}
	pr, hasPR := a.br.prOf(b)
	if hasPR {
		key += fmt.Sprintf("/pr:%+v", pr)
	}
	load := func(ctx context.Context) (detailResult, error) {
		var commits []git.Commit
		heading := "Recent commits"
		if !b.Current {
			var err error
			commits, err = g.ListCommits(ctx, "HEAD.."+b.Ref, 100)
			if err != nil && !errors.Is(err, context.Canceled) {
				// HEAD may be unborn; fall through to the plain log.
				commits = nil
			}
			if len(commits) > 0 {
				heading = "Commits not in HEAD"
			}
		}
		if len(commits) == 0 {
			var err error
			if commits, err = g.ListCommits(ctx, b.Ref, 50); err != nil {
				return detailResult{}, err
			}
		}
		// The totals against the base are a bonus: any failure but a cancel
		// just hides the row.
		var stat *git.Comparison
		if baseRef != "" && !merged && b.Ref != baseRef {
			c, err := g.Compare(ctx, baseRef, b.Ref)
			if errors.Is(err, context.Canceled) {
				return detailResult{}, err
			}
			if err == nil {
				stat = &c
			}
		}
		// Like the totals, the latest tag is a bonus: only a cancel is an error.
		latestTag, err := g.LatestTag(ctx, b.Ref)
		if errors.Is(err, context.Canceled) {
			return detailResult{}, err
		}
		card := branchHead(b, base, merged, stat, latestTag)
		return detailResult{head: func(w int) []string {
			out := card(w)
			if hasPR {
				out = append(out, prBlock(pr, w)...)
			}
			return append(out, branchCommits(heading, commits, time.Now(), w)...)
		}}, nil
	}
	return key, sanitize(b.Name), load
}

func (a *App) branchesKey(msg tea.KeyPressMsg) tea.Cmd {
	b, ok := a.br.selected()
	switch {
	case key.Matches(msg, kNew):
		return a.openPrompt("New branch from HEAD", "", validateName, func(name string) tea.Cmd {
			return a.mutate("create "+sanitize(name), localTimeout, func(ctx context.Context) error { return a.git.CreateBranch(ctx, name) })
		})
	case key.Matches(msg, kCleanup):
		return a.startCleanup()
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kTag):
		return a.openTagCreate(b.Ref, b.Name)
	case key.Matches(msg, kEnter):
		return a.switchTo(b)
	case key.Matches(msg, kRename):
		if b.IsRemote() {
			a.err = "only local branches can be renamed"
			return nil
		}
		old := b.Name
		return a.openPrompt("Rename "+sanitize(old)+" to", old, validateName, func(name string) tea.Cmd {
			return a.mutate("rename", localTimeout, func(ctx context.Context) error { return a.git.RenameBranch(ctx, old, name) })
		})
	case key.Matches(msg, kUpstream):
		return a.editUpstream(b)
	case key.Matches(msg, kDelete), key.Matches(msg, kForceDel):
		return a.deleteBranch(b, key.Matches(msg, kForceDel))
	case key.Matches(msg, kMerge):
		return a.startIntegrate(kindMerge, b)
	case key.Matches(msg, kRebase):
		return a.startIntegrate(kindRebase, b)
	case key.Matches(msg, kInteractive):
		return a.startRebase(b)
	case key.Matches(msg, kPick):
		return a.startPick(b)
	case key.Matches(msg, kCompare):
		return a.startCompare(b)
	case key.Matches(msg, kWorktree):
		return a.startWorktree(b)
	case key.Matches(msg, kOpenPR):
		return a.openPR(b)
	}
	return a.navigate(msg)
}

// openURL is forge.OpenURL, replaced by tests.
var openURL = forge.OpenURL

// openPR opens the pull request of b in the browser.
func (a *App) openPR(b git.Branch) tea.Cmd {
	pr, ok := a.br.prOf(b)
	if !ok {
		a.err, a.info = "", "no PR for "+sanitize(b.Name)
		return nil
	}
	return func() tea.Msg { return openedMsg{number: pr.Number, err: openURL(pr.URL)} }
}

func (a *App) onOpened(m openedMsg) tea.Cmd {
	if m.err != nil {
		a.err, a.info = errLine(m.err), ""
		return nil
	}
	a.err, a.info = "", fmt.Sprintf("opened #%d", m.number)
	return nil
}
