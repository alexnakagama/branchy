package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := New("/r").Update(k)
		if cmd == nil {
			t.Fatalf("%v: no cmd", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v: cmd did not quit", k)
		}
	}
	if _, cmd := New("/r").Update(tea.KeyPressMsg{Code: 'x', Text: "x"}); cmd != nil {
		t.Error("x should not quit")
	}
}

func TestTooSmall(t *testing.T) {
	m, _ := New("/r").Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View().Content, "too small") {
		t.Error("expected too-small message")
	}
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if strings.Contains(m.View().Content, "too small") {
		t.Error("unexpected too-small message")
	}
}

func TestSanitize(t *testing.T) {
	if got := sanitize("/a\x1b[31m\nb"); strings.ContainsAny(got, "\x1b\n") {
		t.Errorf("control chars left: %q", got)
	}
}

func TestErrLineSplitsProgressCarriageReturns(t *testing.T) {
	err := errors.New("git rebase: Rebasing (1/1)\rerror: could not apply abc... msg\nhint: resolve\nhint: more")
	got := errLine(err)
	if want := "git rebase: Rebasing (1/1) error: could not apply abc... msg hint: resolve"; got != want {
		t.Errorf("errLine = %q, want %q", got, want)
	}
}
