package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Commit (`c`) and amend (`A`) from the Status view. The message of a commit
// that did not happen (cancelled or failed) is kept as a draft in memory.

const (
	opCommit = "commit"
	opAmend  = "amend"

	// maxStagedRows caps the staged files handed to the editor.
	maxStagedRows = 200
)

// openEditor opens the commit message editor, for a new commit or an amend.
// Only a new commit saves and clears the draft.
func (a *App) openEditor(title, initial string, amend bool) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	e, cmd := components.NewEditor(theme, title, initial)
	op := opCommit
	if amend {
		op = opAmend
	}
	keep := func(msg string) {
		if amend {
			return
		}
		if strings.TrimSpace(msg) == "" {
			msg = ""
		}
		a.st.draft = msg
	}
	a.modal = &modal{editor: &e, onCancel: keep, accept: func(msg string) tea.Cmd {
		keep(msg) // survives a failing hook; cleared when the commit succeeds
		return a.mutate(op, localTimeout, func(ctx context.Context) error { return a.git.Commit(ctx, msg, amend) })
	}}
	return cmd
}

// startCommit opens the editor at once, so nothing typed after `c` can run as
// a command, and reads the staged changes to list under it.
func (a *App) startCommit() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	staged := false
	for _, f := range a.repo.Files {
		staged = staged || f.Staged()
	}
	if !staged && a.op == git.OpNone {
		a.err = "nothing staged to commit"
		return nil
	}
	a.err, a.info = "", ""
	focus := a.openEditor("Commit message", a.st.draft, false)
	into, g, ctx := a.modal, a.git, a.ctx
	return tea.Batch(focus, func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = stagedMsg{into: into, err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		files, err := g.StagedChanges(c)
		return stagedMsg{into: into, files: files, err: err}
	})
}

// onStaged fills the list under the editor that asked for it. The list is only
// information, so failing to read it does not stop the commit.
func (a *App) onStaged(m stagedMsg) tea.Cmd {
	if a.modal == nil || a.modal != m.into {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	if n := len(m.files); n > 0 {
		e := a.modal.editor
		e.FooterTitle, e.Footer, e.FooterTotal = plural(n, "file")+" staged", stagedRows(m.files), n
	}
	return nil
}

// stagedRows is one "+added -deleted path" line per staged file, capped.
func stagedRows(files []git.ChangedFile) []string {
	n := min(len(files), maxStagedRows)
	rows := make([]string, 0, n)
	for _, f := range files[:n] {
		counts := fmt.Sprintf("+%d -%d", f.Added, f.Deleted)
		if f.Binary {
			counts = "binary"
		}
		rows = append(rows, counts+" "+sanitize(f.Path))
	}
	return rows
}

// startAmend loads the last message, then opens the editor with it.
func (a *App) startAmend() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if a.repo.Initial {
		a.err = "nothing to amend yet"
		return nil
	}
	a.busy, a.err, a.info = "reading last commit", "", ""
	g, ctx := a.git, a.ctx
	return tea.Batch(a.spin.Tick, func() tea.Msg {
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		msg, err := g.LastMessage(c)
		if err == nil && msg == "" {
			err = errors.New("no commit to amend")
		}
		return amendMsg{message: msg, err: err}
	})
}

// onAmend opens the editor on the message of the commit being amended.
func (a *App) onAmend(msg amendMsg) tea.Cmd {
	a.busy = ""
	if msg.err != nil {
		a.err = errLine(msg.err)
		return nil
	}
	title := "Amend commit"
	// Nothing ahead of a live upstream means HEAD is on the remote.
	if a.repo.Upstream != "" && a.repo.UpstreamCounted && a.repo.Ahead == 0 {
		title += " (already pushed; needs a force push)"
	}
	return a.openEditor(title, msg.message, true)
}
