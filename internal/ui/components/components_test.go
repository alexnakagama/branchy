package components

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func k(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func TestConfirmKeys(t *testing.T) {
	tests := []struct {
		destructive bool
		keys        []string
		want        Result
	}{
		{false, []string{"enter"}, Accepted},
		{true, []string{"enter"}, Cancelled}, // default focus is Cancel
		{true, []string{"tab", "enter"}, Accepted},
		{true, []string{"y"}, Accepted},
		{true, []string{"n"}, Cancelled},
		{true, []string{"esc"}, Cancelled},
		{false, []string{"x", "q"}, Pending},
	}
	for _, tt := range tests {
		c := NewConfirm("sure?", tt.destructive)
		got := Pending
		for _, key := range tt.keys {
			c, got = c.Update(k(key))
		}
		if got != tt.want {
			t.Errorf("destructive=%v keys=%v: got %v want %v", tt.destructive, tt.keys, got, tt.want)
		}
	}
}

func TestPromptValidateAndSubmit(t *testing.T) {
	p, _ := NewPrompt("name", "", func(s string) error {
		if s == "" {
			return errEmpty
		}
		return nil
	})
	p, _, res := p.Update(k("enter"))
	if res != Pending || p.err == "" {
		t.Fatalf("empty must be rejected: %v %q", res, p.err)
	}
	p, _, _ = p.Update(k("a"))
	if p.err != "" {
		t.Error("typing clears the error")
	}
	p, _, res = p.Update(k("enter"))
	if res != Accepted || p.Value() != "a" {
		t.Errorf("res=%v value=%q", res, p.Value())
	}
	if _, _, res := p.Update(k("esc")); res != Cancelled {
		t.Error("esc cancels")
	}
}

type constErr string

func (e constErr) Error() string { return string(e) }

const errEmpty = constErr("empty")

func TestEditorRejectsEmpty(t *testing.T) {
	e, _ := NewEditor("msg", "")
	e, _, res := e.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if res != Pending || e.err == "" {
		t.Fatalf("empty message must not submit: %v", res)
	}
	e, _, _ = e.Update(k("h"))
	if _, _, res = e.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}); res != Accepted {
		t.Error("non-empty message should submit")
	}
}
