package ui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Conflict resolution from the Status view (ADR 0012). `O`/`T` take one side of
// a conflicted file whole, `e` opens it in the user's editor.

// sideText says what a side of a conflict holds during op. git's "ours" and
// "theirs" alone mislead: in a rebase "ours" is not the user's work.
func sideText(op git.Operation, s git.Side) string {
	ours := s == git.SideOurs
	word := "theirs"
	if ours {
		word = "ours"
	}
	var what string
	switch {
	case op == git.OpRebase && ours:
		what = "the new base, with the commits replayed so far"
	case op == git.OpRebase:
		what = "your commit being replayed"
	case ours && op == git.OpNone:
		what = "your version from before the apply"
	case ours:
		what = "the version on HEAD"
	case op == git.OpMerge:
		what = "the incoming version being merged"
	case op == git.OpCherryPick:
		what = "the incoming commit being picked"
	case op == git.OpRevert:
		what = "the result of the revert"
	case op == git.OpAm:
		what = "the patch being applied"
	default:
		what = "the stash (or changes being applied)"
	}
	return fmt.Sprintf("%s (git's %q)", what, word)
}

// sideMissing reports whether side s has no version of the conflicted file f,
// so taking it deletes the file. X is our side and Y theirs.
func sideMissing(f git.FileChange, s git.Side) bool {
	switch string([]byte{f.X, f.Y}) {
	case "DD":
		return true
	case "UA", "DU":
		return s == git.SideOurs
	case "AU", "UD":
		return s == git.SideTheirs
	}
	return false
}

// takeText is the confirm for taking side s of f during op.
func takeText(op git.Operation, f git.FileChange, s git.Side) string {
	path, side := sanitize(f.Path), sideText(op, s)
	text := fmt.Sprintf("Take %s for %s?\nThe file is replaced by that version and staged.\nEdits made to it are lost.", side, path)
	if sideMissing(f, s) {
		text = fmt.Sprintf("DELETE %s?\nIt does not exist in %s.\nEdits made to it are lost.", path, side)
	}
	if op == git.OpRebase && s == git.SideOurs {
		text += "\nIf nothing of your commit is left, continuing drops it."
	}
	return text
}

// takeSide confirms, then overwrites the conflicted file f with side s.
func (a *App) takeSide(f git.FileChange, s git.Side) tea.Cmd {
	op := a.op
	g := a.git
	spec := confirmSpec{title: "Resolve conflict", yes: "Take this version", kind: components.KindDanger,
		body: dialogBody{dText(takeText(op, f, s))}}
	if sideMissing(f, s) {
		spec.yes = "Delete the file"
	}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate("resolve", localTimeout, func(ctx context.Context) error {
			// The sides swap meaning between operations: only act on the one
			// the confirm described.
			cur, err := g.InProgress(ctx)
			if err != nil {
				return err
			}
			if cur != op {
				return errors.New("the operation in progress changed; refresh")
			}
			return g.Resolve(ctx, f.Path, s)
		})
	})
}

// editConflict looks up the editor off the UI goroutine; editorReadyMsg then
// hands it the terminal. busy stays set until the editor exits.
func (a *App) editConflict(f git.FileChange) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	a.busy, a.err, a.info = "editor", "", ""
	g, ctx := a.git, a.ctx
	open := func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = editorReadyMsg{err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		cmd, err := g.EditorCmd(c, f.Path)
		return editorReadyMsg{cmd: cmd, err: err}
	}
	return tea.Batch(a.spin.Tick, open)
}

// onEditorReady suspends the TUI and runs the editor.
func (a *App) onEditorReady(m editorReadyMsg) tea.Cmd {
	if m.err != nil {
		a.busy = ""
		a.err = errLine(m.err)
		return a.refresh()
	}
	return tea.ExecProcess(m.cmd, func(err error) tea.Msg { return editorDoneMsg{err: err} })
}

// onEditorDone reloads what the editor may have changed. It does not mark the
// file resolved.
func (a *App) onEditorDone(m editorDoneMsg) tea.Cmd {
	// An interrupt typed while a line-mode editor waited also reached branchy
	// and cancelled its context: no git command could run any more.
	if a.ctx.Err() != nil {
		return a.quit()
	}
	a.busy = ""
	a.dropDetail()
	if m.err != nil {
		a.err = errLine(fmt.Errorf("editor: %w", m.err))
	} else {
		a.info = "editor closed: space marks the file resolved"
	}
	return a.refresh()
}
