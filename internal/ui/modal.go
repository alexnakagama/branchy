package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

// modal is the active dialog, if any. Exactly one of the widgets is set.
type modal struct {
	confirm   *components.Confirm
	prompt    *components.Prompt
	editor    *components.Editor
	checklist *components.Checklist
	choice    *components.Choice
	// accept runs when the dialog is accepted; value is the prompt or editor text.
	accept func(value string) tea.Cmd
	// onCancel, if set, gets the text of a cancelled prompt or editor.
	onCancel func(value string)
	// acceptSel runs when a checklist is accepted, with the ticked rows.
	acceptSel func(selected []int) tea.Cmd
	// acceptChoice runs when a choice is accepted, with the picked row.
	acceptChoice func(int) tea.Cmd
}

// confirmSpec is a confirm with a structured body.
type confirmSpec struct {
	// title sits on the border; yes names the action on the accept button.
	title, yes string
	kind       components.Kind
	body       dialogBody
	// focusCancel starts on Cancel; a danger confirm always does.
	focusCancel bool
}

func (a *App) confirmDialog(s confirmSpec, onYes func() tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c := components.NewDialog(components.Dialog{
		Title: s.title, Yes: sanitize(s.yes), Kind: s.kind,
		Body: s.body.render, FocusCancel: s.focusCancel,
	})
	a.modal = &modal{confirm: &c, accept: func(string) tea.Cmd { return onYes() }}
	return nil
}

func (a *App) openPrompt(title, initial string, validate func(string) error, onOK func(string) tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	p, cmd := components.NewPrompt(theme, title, initial, validate)
	a.modal = &modal{prompt: &p, accept: onOK}
	return cmd
}

func (a *App) openChoice(title string, items []components.ChoiceItem, onPick func(int) tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c := components.NewChoice(title, items)
	a.modal = &modal{choice: &c, acceptChoice: onPick}
	return nil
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
	case m.choice != nil:
		k, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		var c components.Choice
		c, res = m.choice.Update(k)
		m.choice = &c
	}
	switch res {
	case components.Accepted:
		a.modal = nil
		if m.checklist != nil {
			return m.acceptSel(m.checklist.Selected())
		}
		if m.choice != nil {
			return m.acceptChoice(m.choice.Selected())
		}
		return m.accept(text)
	case components.Cancelled:
		a.modal = nil
		if m.onCancel != nil {
			m.onCancel(text)
		}
		return nil
	}
	return cmd
}

func (a *App) modalView(bodyH int) string {
	m := a.modal
	switch {
	case m.confirm != nil:
		return m.confirm.View(theme, a.width, bodyH)
	case m.prompt != nil:
		return m.prompt.View(theme, a.width)
	case m.checklist != nil:
		return m.checklist.View(theme, a.width, bodyH)
	case m.choice != nil:
		return m.choice.View(theme, a.width, bodyH)
	default:
		return m.editor.View(theme, a.width, bodyH)
	}
}
