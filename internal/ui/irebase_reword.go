package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// startReword opens the editor on the selected commit's message, loading it
// first if needed.
func (a *App) startReword() tea.Cmd {
	s, ok := a.rb.selected()
	if !ok {
		return nil
	}
	if s.Message != "" {
		return a.editReword(s.Commit, s.Message)
	}
	g, ctx, seq, c := a.git, a.ctx, a.rb.seq, s.Commit
	return func() (msg tea.Msg) {
		m := rebaseMessageMsg{seq: seq, commit: c}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		tctx, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m.message, m.err = g.CommitMessage(tctx, c.Hash)
		return m
	}
}

func (a *App) onRebaseMessage(m rebaseMessageMsg) tea.Cmd {
	if a.view != viewRebase || m.seq != a.rb.seq || a.modal != nil {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	// The editor normalizes tabs and the like; compare against its version.
	e, _ := components.NewEditor(theme, "", unixLines(m.message))
	a.rb.originals[m.commit.Hash] = e.Value()
	return a.editReword(m.commit, m.message)
}

func (a *App) editReword(c git.Commit, message string) tea.Cmd {
	message = unixLines(message)
	e, cmd := components.NewEditor(theme, "Reword "+sanitize(c.Short), message)
	e.Submit = "keep message"
	hash := c.Hash
	a.modal = &modal{editor: &e, accept: func(text string) tea.Cmd {
		a.rb.reword(hash, text)
		return nil
	}}
	return cmd
}

// unixLines turns CRLF into LF; the editor would read it as two line breaks.
func unixLines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
