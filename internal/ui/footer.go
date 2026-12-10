package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// hint is one key of the footer and what it does.
type hint struct{ key, label string }

const hintGap = "  "

// groupSep goes between the footer's groups of hints.
const groupSep = " │ "

func drawHints(hints []hint, dimKeys bool) string {
	key := styleKey
	if dimKeys {
		key = styleDim
	}
	parts := make([]string, len(hints))
	for i, h := range hints {
		parts[i] = key.Render(h.key) + " " + styleDim.Render(h.label)
	}
	return strings.Join(parts, hintGap)
}

// drawGroups draws the non-empty groups with a dim rule between them. The
// shared group has dim keys, so the view's own keys stand out.
func drawGroups(view, shared, pinned []hint) string {
	var parts []string
	for i, g := range [][]hint{view, shared, pinned} {
		if len(g) > 0 {
			parts = append(parts, drawHints(g, i == 1))
		}
	}
	return strings.Join(parts, styleDim.Render(groupSep))
}

// fitHints draws as many hints as fit in w cells. Whole hints are dropped from
// the end: the shared ones first, then the view's. Pinned ones (the way out)
// stay.
func fitHints(view, shared, pinned []hint, w int) string {
	for nv, ns := len(view), len(shared); ; {
		s := drawGroups(view[:nv:nv], shared[:ns:ns], pinned)
		if (nv == 0 && ns == 0) || lipgloss.Width(s) <= w {
			return fit(s, w)
		}
		if ns > 0 {
			ns--
		} else {
			nv--
		}
	}
}

// footer is the bottom line: the busy, error or info message on the left and
// the key hints on the right. A message longer than half the width gets the
// whole line.
func (a *App) footer() string {
	var msg string
	switch {
	case a.busy != "":
		msg = a.spin.View() + " " + styleBold.Render(sanitize(a.busy)) + "…"
	case a.err != "":
		text := sanitize(a.err)
		if monochrome {
			text = "error: " + text // bold alone does not say so
		}
		msg = styleErr.Render(text)
	case a.info != "":
		msg = styleInfo.Render(sanitize(a.info))
	}
	used := lipgloss.Width(msg)
	if used > a.width/2 {
		return fit(msg, a.width)
	}
	if used > 0 {
		used += len(hintGap)
	}
	view, shared, pinned := a.hints()
	right := fitHints(view, shared, pinned, a.width-used)
	pad := max(a.width-lipgloss.Width(msg)-lipgloss.Width(right), 0)
	return msg + strings.Repeat(" ", pad) + right
}

// hints are the keys worth showing for what is on screen: the view's own, the
// ones shared by every view, and the pinned ones.
func (a *App) hints() (view, shared, pinned []hint) {
	if a.help && a.modal == nil {
		return []hint{{"j/k", "scroll"}, {"g/G", "top/bottom"}}, nil, []hint{{"esc", "close"}}
	}
	if a.pal != nil {
		return []hint{{"↑/↓", "move"}}, nil, []hint{{"enter", "run"}, {"esc", "close"}}
	}
	commands, help, quit := hint{":", "commands"}, hint{"?", "help"}, hint{"q", "quit"}
	if a.view == viewRebase {
		if a.rb.fixup {
			return []hint{{"j/k", "commit"}, {"tab", "diff"}}, nil,
				[]hint{{"enter", "fold into it"}, {"esc", "back"}, help}
		}
		// No filter, fetch or pull here: those letters edit the plan.
		return []hint{{"p", "pick"}, {"s", "squash"}, {"f", "fixup"}, {"d", "drop"}, {"r", "reword"}, {"J/K", "move"}}, nil,
			[]hint{{"enter", "run"}, {"esc", "back"}, help}
	}
	view = append(opHints(a.op), a.viewHints()...)
	shared = []hint{{"/", "filter"}, {"f", "fetch"}, {"p", "pull"}}
	// A view that leads with push already lists it.
	if push := (hint{"P", "push"}); !slices.Contains(view, push) {
		shared = append(shared, push)
	}
	return view, shared, []hint{commands, help, quit}
}

func (a *App) viewHints() []hint {
	switch a.view {
	case viewBranches:
		hints := []hint{{"enter", "switch"}}
		if b, ok := a.br.selected(); ok {
			if _, ok := a.br.prOf(b); ok {
				hints = append(hints, hint{"o", "open PR"})
			}
		}
		return append(hints, hint{"n", "new"}, hint{"R", "rename"}, hint{"d", "delete"}, hint{"m", "merge"}, hint{"b", "rebase"}, hint{"c", "cleanup"}, hint{"w", "worktree"})
	case viewStatus:
		return a.statusHints()
	case viewStash:
		return []hint{{"enter", "apply"}, {"o", "pop"}, {"d", "drop"}, {"s", "stash"}}
	case viewReflog:
		return []hint{{"enter", "patch/stat"}, {"n", "branch here"}, {"R", "reset here"}}
	case viewWorktrees:
		return []hint{{"d", "remove"}, {"c", "prune"}}
	case viewTags:
		return []hint{{"enter", "go to commit"}, {"n", "new"}, {"P", "push"}, {"d", "delete"}, {"D", "delete + remote"}}
	case viewCompare:
		return []hint{{"j/k", "file"}, {"t", "base/HEAD"}, {"L", "history"}, {"esc", "back"}}
	case viewFileLog:
		if a.fl.blame.on {
			return []hint{{"enter", "commit"}, {",", "blame parent"}, {"esc", "history"}}
		}
		return []hint{{"j/k", "commit"}, {"B", "blame"}, {"esc", "back"}}
	case viewLog:
		return []hint{{"enter", "patch/stat"}, {"a", "HEAD/all"}, {"y", "copy hash"}, {"n", "branch here"}, {"L", "file history"}}
	}
	return nil
}

func (a *App) statusHints() []hint {
	e, ok := a.st.selected()
	committed := ok && e.sec == secCommitted
	if a.detailFocus {
		if committed {
			return []hint{{"j/k", "scroll"}, {"tab", "files"}}
		}
		return []hint{{"n/N", "hunk"}, {"space", "stage/unstage hunk"}, {"x", "discard hunk"}, {"j/k", "scroll"}, {"tab", "files"}}
	}
	switch {
	case committed:
		keys := []hint{{"c", "commit"}, {"A", "amend"}, {"M", "fixup"}, {"s", "stash"}}
		if pushable(a.repo) {
			keys = append([]hint{{"P", "push"}}, keys...)
		}
		return keys
	case ok && e.sec == secConflict:
		return []hint{{"O", "ours"}, {"T", "theirs"}, {"e", "edit"}, {"space", "resolved"}, {"c", "commit"}, {"s", "stash"}}
	case ok && e.sec == secStaged:
		return []hint{{"space", "unstage"}, {"c", "commit"}, {"A", "amend"}, {"M", "fixup"}, {"s", "stash"}, {"tab", "hunks"}}
	}
	return []hint{{"space", "stage"}, {"a", "all"}, {"x", "discard"}, {"c", "commit"}, {"A", "amend"}, {"s", "stash"}, {"tab", "hunks"}}
}

// opHints are the footer hints for an operation in progress.
func opHints(op git.Operation) []hint {
	abort := hint{"X", "abort"}
	switch op {
	case git.OpMerge:
		return []hint{{"C", "continue"}, abort}
	case git.OpRebase, git.OpCherryPick, git.OpRevert:
		return []hint{{"C", "continue"}, {"S", "skip"}, abort}
	case git.OpNone:
		return nil
	}
	return []hint{abort}
}
