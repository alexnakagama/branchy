package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

func TestModalChoice(t *testing.T) {
	a, _ := startApp(t)
	picked := -1
	open := func() {
		a.openChoice("Pick one", []components.ChoiceItem{{Label: "first"}, {Label: "second", Hint: "the other"}},
			func(i int) tea.Cmd { picked = i; return nil })
	}

	open()
	press(t, a, "j")
	mustContain(t, a, "Pick one", "> second", "the other")
	press(t, a, "enter")
	if picked != 1 || a.modal != nil {
		t.Errorf("enter: picked %d, modal %v", picked, a.modal)
	}

	picked = -1
	open()
	press(t, a, "esc")
	if picked != -1 || a.modal != nil {
		t.Errorf("esc: picked %d, modal %v", picked, a.modal)
	}

	a.busy = "fetch"
	open()
	if a.modal != nil {
		t.Error("no dialog may open while busy")
	}
}
