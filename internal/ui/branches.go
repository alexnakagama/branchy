package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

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

func plainTrack(b git.Branch) string {
	var s string
	if b.Ahead > 0 {
		s += fmt.Sprintf(" %s%d", icons.ahead, b.Ahead)
	}
	if b.Behind > 0 {
		s += fmt.Sprintf(" %s%d", icons.behind, b.Behind)
	}
	if b.Gone {
		s += " gone"
	}
	return s
}

// branchHead draws the summary of a branch.
func branchHead(b git.Branch, base string, merged bool) func(width int) []string {
	return func(width int) []string {
		rows := []kvRow{{key: "branch", val: []piece{{b.Name, styleRefHead}, {b.Hash, styleYellow}}}}
		if b.Upstream != "" {
			up := []piece{{b.Upstream, styleRed}}
			if track := strings.TrimSpace(plainTrack(b)); track != "" {
				up = append(up, piece{track, styleCyan})
			}
			rows = append(rows, kvRow{key: "upstream", val: up})
		}
		if !b.Date.IsZero() {
			rows = append(rows, kvRow{key: "latest", val: []piece{{relTime(b.Date) + " ·", styleDim}, {text: b.Subject}}})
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
		return append(kvBlock(rows, width), "")
	}
}

// commitList is a heading and one line per commit, for the branch and worktree
// details.
func commitList(heading string, commits []git.Commit) string {
	var sb strings.Builder
	sb.WriteString(heading + "\n")
	for _, c := range commits {
		fmt.Fprintf(&sb, "%s  %-12s %s  %s\n", c.Short, relTime(c.Date), c.Author, c.Subject)
	}
	return sb.String()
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
	base, merged := baseName(a.br.base), a.br.isMerged(b)
	key := fmt.Sprintf("branch:%s@%s/%s/%s/%t", b.Ref, b.Hash, head, base, merged)
	if b.Elsewhere() {
		key += "/" + b.Worktree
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
		return detailResult{text: commitList(heading, commits), head: branchHead(b, base, merged)}, nil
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
	}
	return a.navigate(msg)
}
