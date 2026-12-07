package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

// modal is the active dialog, if any. Exactly one of the widgets is set.
type modal struct {
	confirm   *components.Confirm
	prompt    *components.Prompt
	editor    *components.Editor
	checklist *components.Checklist
	// accept runs when the dialog is accepted; value is the prompt or editor text.
	accept func(value string) tea.Cmd
	// acceptSel runs when a checklist is accepted, with the ticked rows.
	acceptSel func(selected []int) tea.Cmd
}

func (a *App) confirm(text string, destructive bool, onYes func() tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c := components.NewConfirm(text, destructive)
	a.modal = &modal{confirm: &c, accept: func(string) tea.Cmd { return onYes() }}
	return nil
}

func (a *App) openPrompt(title, initial string, validate func(string) error, onOK func(string) tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	p, cmd := components.NewPrompt(title, initial, validate)
	a.modal = &modal{prompt: &p, accept: onOK}
	return cmd
}

func (a *App) openEditor(title, initial string, amend bool) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	e, cmd := components.NewEditor(title, initial)
	a.modal = &modal{editor: &e, accept: func(msg string) tea.Cmd {
		return a.mutate("commit", localTimeout, func(ctx context.Context) error { return a.git.Commit(ctx, msg, amend) })
	}}
	return cmd
}

func (a *App) modalUpdate(msg tea.Msg) tea.Cmd {
	m := a.modal
	if m == nil {
		return nil
	}
	var (
		res  components.Result
		cmd  tea.Cmd
		text string
	)
	switch {
	case m.confirm != nil:
		k, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		var c components.Confirm
		c, res = m.confirm.Update(k)
		m.confirm = &c
	case m.prompt != nil:
		var p components.Prompt
		p, cmd, res = m.prompt.Update(msg)
		m.prompt, text = &p, p.Value()
	case m.editor != nil:
		var e components.Editor
		e, cmd, res = m.editor.Update(msg)
		m.editor, text = &e, e.Value()
	case m.checklist != nil:
		k, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		var c components.Checklist
		c, res = m.checklist.Update(k)
		m.checklist = &c
	}
	switch res {
	case components.Accepted:
		a.modal = nil
		if m.checklist != nil {
			return m.acceptSel(m.checklist.Selected())
		}
		return m.accept(text)
	case components.Cancelled:
		a.modal = nil
		return nil
	}
	return cmd
}

func (a *App) modalView(bodyH int) string {
	m := a.modal
	switch {
	case m.confirm != nil:
		return m.confirm.View(theme, a.width)
	case m.prompt != nil:
		return m.prompt.View(theme, a.width)
	case m.checklist != nil:
		return m.checklist.View(theme, a.width, bodyH)
	default:
		return m.editor.View(theme, a.width, bodyH)
	}
}
