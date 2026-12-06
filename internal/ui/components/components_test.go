package components

import (
	"strings"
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

func items(n int) []ChecklistItem {
	out := make([]ChecklistItem, n)
	for i := range out {
		out[i].Label = string(rune('a' + i))
	}
	return out
}

func press(c Checklist, keys ...string) (Checklist, Result) {
	res := Pending
	for _, key := range keys {
		c, res = c.Update(k(key))
	}
	return c, res
}

func TestChecklistToggleAndSelected(t *testing.T) {
	orig := items(3)
	c := NewChecklist("t", orig)
	c, _ = press(c, " ", "j", "j", " ")
	if got := c.Selected(); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("selected %v", got)
	}
	c, _ = press(c, " ") // untick the one under the cursor
	if got := c.Selected(); len(got) != 1 || got[0] != 0 {
		t.Errorf("selected %v", got)
	}
	if orig[0].Checked {
		t.Error("NewChecklist must copy its items")
	}
}

func TestChecklistToggleAll(t *testing.T) {
	c := NewChecklist("t", items(3))
	c, _ = press(c, "a")
	if len(c.Selected()) != 3 {
		t.Errorf("a ticks everything: %v", c.Selected())
	}
	c, _ = press(c, "a")
	if len(c.Selected()) != 0 {
		t.Errorf("a on a full list clears it: %v", c.Selected())
	}
	c, _ = press(c, " ", "a") // partly ticked: tick all
	if len(c.Selected()) != 3 {
		t.Errorf("a on a partly ticked list ticks all: %v", c.Selected())
	}
}

func TestChecklistToggleAllSkipsRiskyRows(t *testing.T) {
	its := items(3)
	its[1].Danger = true
	c := NewChecklist("t", its)
	c, _ = press(c, "a")
	if got := c.Selected(); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("a must not tick the risky row: %v", got)
	}
	c, _ = press(c, "j", " ", "a") // the risky row ticked by hand stays ticked by a, then all non-risky clear
	if got := c.Selected(); len(got) != 0 && len(got) != 1 {
		t.Errorf("selected %v", got)
	}
}

func TestChecklistAcceptNeedsATick(t *testing.T) {
	c := NewChecklist("t", items(2))
	c, res := press(c, "enter")
	if res != Pending || c.hint == "" {
		t.Fatalf("enter with nothing ticked must be refused with a hint: %v %q", res, c.hint)
	}
	c, res = press(c, "j") // any key clears the hint
	if c.hint != "" || res != Pending {
		t.Errorf("hint should clear: %q", c.hint)
	}
	_, res = press(c, " ", "enter")
	if res != Accepted {
		t.Errorf("enter with a tick: %v", res)
	}
}

func TestChecklistCancelAndBounds(t *testing.T) {
	for _, key := range []string{"esc", "ctrl+c"} {
		c := NewChecklist("t", items(2))
		if _, res := press(c, "a", key); res != Cancelled {
			t.Errorf("%s: %v", key, res)
		}
	}
	c := NewChecklist("t", items(2))
	c, _ = press(c, "k", "k", "j", "j", "j", "j")
	if c.cursor != 1 {
		t.Errorf("cursor must stay in range: %d", c.cursor)
	}
	c, _ = press(c, "g")
	if c.cursor != 0 {
		t.Errorf("g goes to the top: %d", c.cursor)
	}
	empty := NewChecklist("t", nil)
	empty, _ = press(empty, "j", " ", "a", "G")
	if _, res := press(empty, "enter"); res != Pending {
		t.Errorf("an empty list can't be accepted: %v", res)
	}
	_ = empty.View(testTheme, 80, 20) // must not panic
}

func TestChecklistViewScrolls(t *testing.T) {
	c := NewChecklist("clean", items(26))
	c, _ = press(c, "G")
	out := c.View(testTheme, 80, 16)
	if !strings.Contains(out, "z") || strings.Contains(out, "[ ] a") {
		t.Errorf("the cursor row must be visible and the top scrolled away:\n%s", out)
	}
	if !strings.Contains(out, "0 of 26 ticked") {
		t.Errorf("title should count ticks:\n%s", out)
	}
}

// testTheme is the zero theme: unstyled, which is enough to check the text.
var testTheme = Theme{}
