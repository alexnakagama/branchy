package ui

import (
	"testing"

	"charm.land/bubbles/v2/key"
)

func TestKeyMsg(t *testing.T) {
	for _, s := range []string{"enter", "esc", "space", "tab", "up", "down", "backspace", "ctrl+p", "ctrl+s", "a", "P", ":", "/", "?", "1"} {
		if got := keyMsg(s).String(); got != s {
			t.Errorf("keyMsg(%q).String() = %q", s, got)
		}
	}
	for _, b := range []key.Binding{kQuit, kSpace, kEnter, kEsc, kTab, kPush, kFilter} {
		if !key.Matches(keyMsg(b.Keys()[0]), b) {
			t.Errorf("keyMsg(%q) does not match its binding", b.Keys()[0])
		}
	}
}
