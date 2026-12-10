package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Remote actions: upstream (`u`), deleting a branch on its remote (`d`) and
// push (`P`), including what happens when it needs a remote or is rejected.

// deleteRemoteBranch confirms, then deletes b on its remote. The confirm and
// the done message both carry the hash, so the branch can be recreated.
func (a *App) deleteRemoteBranch(b git.Branch) tea.Cmd {
	name := sanitize(b.Name)
	text := fmt.Sprintf("Delete %s ON THE REMOTE?\nBranch %s is removed from %s for everyone (it is at %s). branchy can't undo this.",
		name, sanitize(b.Short), sanitize(b.Remote), b.Hash)
	spec := confirmSpec{title: "Delete remote branch", yes: "Delete on " + b.Remote, kind: components.KindDanger,
		body: dialogBody{dText(text), dCard(kv("remote", b.Remote), kv("branch", b.Short), kv("commit", b.Hash))}}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate(fmt.Sprintf("delete %s (was %s)", name, b.Hash), remoteTimeout,
			func(ctx context.Context) error { return a.git.DeleteRemoteBranch(ctx, b) })
	})
}

// remoteBranchName returns the name ("origin/main") of the listed remote
// branch that upstream refers to. git prints "remotes/origin/main" when the
// short form is ambiguous. Anything else is returned unchanged.
func (v *branchesView) remoteBranchName(upstream string) string {
	for _, b := range v.branches {
		if b.IsRemote() && (upstream == b.Name || upstream == "remotes/"+b.Name) {
			return b.Name
		}
	}
	return upstream
}

func (v *branchesView) hasRemoteBranch(name string) bool {
	return slices.ContainsFunc(v.branches, func(b git.Branch) bool { return b.IsRemote() && b.Name == name })
}

// promptSafe returns s if a prompt can show it and hand it back unchanged.
// Otherwise it returns "?", which no ref name can be, so enter on the prefill
// is refused instead of choosing another branch (a trimmed name) or displaying
// reordered text (bidirectional overrides).
func promptSafe(s string) string {
	if s != strings.TrimSpace(sanitize(s)) || utf8.RuneCountInString(s) > components.PromptLimit {
		return "?"
	}
	return s
}

// editUpstream asks for the upstream of a local branch; empty input unsets it.
func (a *App) editUpstream(b git.Branch) tea.Cmd {
	if b.IsRemote() {
		a.err = "only local branches have an upstream"
		return nil
	}
	current := a.br.remoteBranchName(b.Upstream)
	initial := current
	if initial == "" && len(a.br.remotes) > 0 {
		initial = a.br.remotes[0] + "/" + b.Short
	}
	initial = promptSafe(initial)
	validate := func(s string) error {
		if s == "" || s == current || a.br.hasRemoteBranch(s) {
			return nil
		}
		return errors.New("no such remote branch (fetch with f, or push it first)")
	}
	name := sanitize(b.Name)
	return a.openPrompt("Upstream of "+name+" (empty to unset)", initial, validate, func(up string) tea.Cmd {
		switch {
		case up == "":
			// Not skipped when current is empty: config can hold an upstream
			// that the branch list can't show.
			return a.mutate("unset upstream of "+name, localTimeout,
				func(ctx context.Context) error { return a.git.UnsetUpstream(ctx, b.Name) })
		case up == current:
			a.err, a.info = "", "upstream of "+name+" unchanged"
			return nil
		}
		return a.mutate("set upstream of "+name+" to "+sanitize(up), localTimeout,
			func(ctx context.Context) error { return a.git.SetUpstream(ctx, b.Name, "refs/remotes/"+up) })
	})
}

// push pushes the current branch and remembers that it may have to ask which
// remote to use or offer a rebase (see onOpDone).
func (a *App) push() tea.Cmd {
	cmd := a.mutateInfo("push", remoteTimeout, a.git.Push)
	if cmd != nil {
		a.br.askRemote = true
	}
	return cmd
}

// pickRemote asks where to push a branch that has no upstream. It starts
// empty, so keys typed while the push was running can't pick one.
func (a *App) pickRemote(amb *git.AmbiguousRemoteError) tea.Cmd {
	branch, remotes := amb.Branch, amb.Remotes
	name := sanitize(branch)
	validate := func(s string) error {
		if slices.Contains(remotes, s) {
			return nil
		}
		return errors.New("type one of the remotes listed above")
	}
	title := fmt.Sprintf("Push %s to which remote? (%s)", name, sanitize(strings.Join(remotes, ", ")))
	return a.openPrompt(title, "", validate, func(remote string) tea.Cmd {
		return a.mutateInfo("push "+name+" to "+sanitize(remote), remoteTimeout,
			func(ctx context.Context) (string, error) { return a.git.PushTo(ctx, branch, remote) })
	})
}

// rejectedPrefix starts every message about a rejected push that could not be
// followed by the rebase offer, so it is clear nothing was sent.
const rejectedPrefix = "push rejected, the remote is ahead: "

// fetchRejected fetches after a push of branch was refused because the remote
// is ahead, remembering to offer a rebase onto the upstream ref onto.
func (a *App) fetchRejected(branch, onto string) tea.Cmd {
	cmd := a.mutate("fetch after rejected push", remoteTimeout, a.git.Fetch)
	if cmd != nil {
		a.br.rebaseOnto, a.br.rejected = onto, branch
	}
	return cmd
}

// offerRebase opens the `b` preview and confirm against the upstream. Nothing
// is pushed afterwards: the user presses `P` again.
func (a *App) offerRebase(branch, onto string) tea.Cmd {
	name := strings.TrimPrefix(onto, "refs/remotes/")
	// A dialog must not appear under the keys of someone typing a filter or a
	// palette search.
	if a.modal != nil || a.pal != nil || a.list().filtering {
		a.err = rebaseLater(name)
		return nil
	}
	a.help = false
	cmd := a.startIntegrate(kindRebase, git.Branch{Name: name, Ref: onto})
	if cmd == nil {
		a.err = rejectedPrefix + a.err
		return nil
	}
	a.br.rejected = branch
	a.info = "push rejected: the remote is ahead; nothing was pushed"
	return cmd
}

// rebaseLater reports a rejected push whose rebase offer can't be shown.
func rebaseLater(upstream string) string {
	return rejectedPrefix + "rebase onto " + sanitize(upstream) + " (b in Branches), then push again"
}

// rejectedRefusal says why the preview m, taken after a rejected push of
// branch, must not become a confirm, or returns "".
func rejectedRefusal(branch string, m integrateMsg) string {
	switch {
	case m.err != nil:
		return rejectedPrefix + errLine(m.err)
	case m.refusal != "":
		return rejectedPrefix + m.refusal
	case m.head != branch:
		return rejectedPrefix + sanitize(branch) + " is no longer checked out"
	case m.in.UpToDate():
		return "push rejected, but fetching showed nothing new: check the remote's push URL"
	}
	return ""
}
