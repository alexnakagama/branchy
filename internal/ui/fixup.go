package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Fixup of an earlier commit with the staged changes (ADR 0015). `M` in Status
// scans the commits and opens the rebase view in fixup mode; `enter` confirms
// and runs git.Fixup.

// fixupRefusal says why a fixup can't start in this state, or returns "" when
// it can. The checks run in the order the user should fix them.
func fixupRefusal(st git.Status, op git.Operation) string {
	// An operation in progress, a detached HEAD and an unborn branch are
	// refused as for a rebase; changes are judged here, as some must be staged.
	clean := st
	clean.Files = nil
	if r := integrateRefusal("fixup", clean, op); r != "" {
		return r
	}
	if st.HasConflict {
		return "resolve the conflicts first (O, T or e)"
	}
	staged, unstaged := false, ""
	for _, f := range st.Files {
		staged = staged || f.Staged()
		if unstaged == "" && f.Unstaged() {
			unstaged = f.Path
		}
	}
	switch {
	case !staged:
		return "nothing staged to fix up with"
	case unstaged != "":
		// Named, as stashing can't clean everything (a dirty submodule).
		return "unstaged changes in " + sanitize(unstaged) + ": stash or stage them first"
	}
	return ""
}

// startFixup handles `M`: preflight on the loaded state, then the scan.
func (a *App) startFixup() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if a.repoLoaded {
		if r := fixupRefusal(a.repo, a.op); r != "" {
			a.err, a.info = r, ""
			return nil
		}
	}
	return a.scanCommits(true, fixupRefusal)
}

// fixupKey is rebaseKey in fixup mode. Only moving around, picking and leaving
// work: the plan keys and the global actions behind the same letters are
// swallowed.
func (a *App) fixupKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case key.Matches(msg, kEsc):
		if a.detailFocus {
			a.detailFocus = false
			return nil, true
		}
		return a.setView(viewStatus), true
	case key.Matches(msg, kEnter):
		// Never act on a row while the other pane has the focus.
		if a.detailFocus {
			return nil, true
		}
		a.err, a.info = "", ""
		return a.confirmFixup(), true
	case key.Matches(msg, kUp, kDown, kTop, kBottom, kPgUp, kPgDown, kTab, kHelp, kPalette, kQuit,
		kView1, kView2, kView3, kView4, kView5, kView6, kView7):
		return nil, false
	}
	return nil, true
}

// fixupConfirmText describes folding the staged changes into target, which
// must be one of the commits of scan.
func fixupConfirmText(scan git.RebaseScan, target string) dialogBody {
	at := max(slices.IndexFunc(scan.Commits, func(c git.Commit) bool { return c.Hash == target }), 0)
	rewritten, pushed := scan.Commits[at:], 0
	for _, c := range rewritten {
		if scan.Pushed[c.Hash] {
			pushed++
		}
	}
	head := sanitize(scan.Branch)
	text := fmt.Sprintf("Fold the staged changes into %s %s?\nRewrites %s of %s.",
		shortHash(target), clip(sanitize(rewritten[0].Subject), maxSubjectWidth),
		plural(len(rewritten), "commit"), head)
	text += "\nStaged: " + stagedList(scan.Staged) + "."
	if pushed > 0 {
		text += fmt.Sprintf("\n%s of %s %s already pushed: you will need a force push (F).",
			plural(pushed, "commit"), head, isAre(pushed))
	}
	body := dialogBody{dText(text)}
	if pushed > 0 {
		body = append(body, dPills("force push needed"))
	}
	// The reset also removes the changes from the files: say where they remain.
	return append(body, dText(fmt.Sprintf("Undo: in Reflog (5), select %s and press R."+
		"\nThat removes these changes from your files too; the reflog keeps the fixup! commit.",
		shortHash(scan.Head))))
}

// stagedList names the first few files.
func stagedList(paths []string) string {
	const shown = 5
	names := make([]string, 0, shown)
	for _, p := range paths[:min(len(paths), shown)] {
		names = append(names, clip(sanitize(p), maxSubjectWidth))
	}
	list := strings.Join(names, ", ")
	if more := len(paths) - shown; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}

// confirmFixup handles `enter` in fixup mode.
func (a *App) confirmFixup() tea.Cmd {
	step, ok := a.rb.selected()
	if !ok || a.guardBusy() {
		return nil
	}
	scan, target := a.rb.scan, step.Commit.Hash
	spec := confirmSpec{title: "Fixup", yes: "Fold into " + shortHash(target), kind: components.KindDanger,
		body: fixupConfirmText(scan, target)}
	return a.confirmDialog(spec, func() tea.Cmd {
		g := a.git
		run := a.mutate("fixup", rebaseTimeout, func(ctx context.Context) error {
			return g.Fixup(ctx, scan, target)
		})
		a.rb.running = run != nil
		return run
	})
}
