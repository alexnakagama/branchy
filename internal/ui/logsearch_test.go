package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestParseLogQuery(t *testing.T) {
	tests := []struct {
		in   string
		want git.LogQuery
		err  bool
	}{
		{in: ""},
		{in: "   "},
		{in: "fix", want: git.LogQuery{Text: "fix"}},
		{in: "  fix   the bug ", want: git.LogQuery{Text: "fix the bug"}},
		{in: "@ana", want: git.LogQuery{Author: "ana"}},
		{in: "+parseGraph(", want: git.LogQuery{Pickaxe: "parseGraph("}},
		{in: `~func \w+`, want: git.LogQuery{Regex: `func`, Text: `\w+`}},
		{in: `~"func \w+"`, want: git.LogQuery{Regex: `func \w+`}},
		{in: "path:internal/ui", want: git.LogQuery{Path: "internal/ui"}},
		{in: `fix @"Ana Lima" +x ~y path:"a b.go" bug`, want: git.LogQuery{
			Text: "fix bug", Author: "Ana Lima", Pickaxe: "x", Regex: "y", Path: "a b.go",
		}},
		{in: `"two  spaces"`, want: git.LogQuery{Text: "two  spaces"}},
		{in: `"@ana" "path:x"`, want: git.LogQuery{Text: "@ana path:x"}},
		{in: "a@b.com c++", want: git.LogQuery{Text: "a@b.com c++"}},
		{in: "+--all", want: git.LogQuery{Pickaxe: "--all"}},
		{in: "@a @b", err: true},
		{in: "+a +b", err: true},
		{in: "~a ~b", err: true},
		{in: "path:a path:b", err: true},
		{in: "@", err: true},
		{in: "fix +", err: true},
		{in: "~", err: true},
		{in: "path:", err: true},
		{in: `@""`, err: true},
		{in: `""`, err: true},
		{in: `"open`, err: true},
		{in: `@"Ana Lima`, err: true},
	}
	for _, tt := range tests {
		got, err := parseLogQuery(tt.in)
		if (err != nil) != tt.err || got != tt.want {
			t.Errorf("parseLogQuery(%q) = %+v, %v; want %+v, error %v", tt.in, got, err, tt.want, tt.err)
		}
	}
}

// search submits query in the `ctrl+f` prompt, replacing what it holds.
func search(t *testing.T, a *App, query string) {
	t.Helper()
	press(t, a, "ctrl+f")
	if a.modal == nil {
		t.Fatalf("no search prompt:\n%s", screen(a))
	}
	for range a.modal.prompt.Value() {
		press(t, a, "backspace")
	}
	for _, r := range query {
		if r == ' ' {
			press(t, a, "space")
		} else {
			press(t, a, string(r))
		}
	}
	press(t, a, "enter")
}

func TestLogSearch(t *testing.T) {
	a, _ := logApp(t)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	search(t, a, "on")
	mustContain(t, a, `Log · HEAD · search "on" · 2`, "on main", "on feature")
	if got := a.lg.commits(); got != 2 {
		t.Errorf("%d commits:\n%s", got, screen(a))
	}

	// "only elsewhere" matches too.
	press(t, a, "a")
	mustContain(t, a, `Log · all · search "on" · 3`)
	press(t, a, "r")
	mustContain(t, a, `Log · all · search "on" · 3`)

	// esc clears the local filter first, then the search.
	press(t, a, "/", "m", "a", "i", "n", "enter")
	press(t, a, "esc")
	if a.lg.list.filter != "" || a.lg.shownQuery != "on" {
		t.Fatalf("filter = %q, query = %q", a.lg.list.filter, a.lg.shownQuery)
	}
	press(t, a, "esc")
	mustContain(t, a, "Log · all (5)")
}

func TestLogSearchNoMatches(t *testing.T) {
	a, _ := logApp(t)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	search(t, a, "elsewhere")
	mustContain(t, a, `search "elsewhere" · no matches`, "No matching commits.")
	press(t, a, "a")
	mustContain(t, a, `Log · all · search "elsewhere" · 1`, "only elsewhere")
	search(t, a, "")
	mustContain(t, a, "Log · all (5)")
}

func TestLogSearchBadQuery(t *testing.T) {
	a, _ := logApp(t)
	search(t, a, "@")
	if a.modal == nil {
		t.Fatalf("a bad query closed the prompt:\n%s", screen(a))
	}
	mustContain(t, a, "@ needs a value")
}

func TestLogSearchFailureKeepsRows(t *testing.T) {
	a, _ := logApp(t)
	search(t, a, "~(")
	if a.err == "" || a.lg.query != "" || a.lg.inSearch() {
		t.Errorf("err = %q, query = %q", a.err, a.lg.query)
	}
	mustContain(t, a, "Log · HEAD (4)")
}

func TestLogSearchEscDropsRunning(t *testing.T) {
	a, _ := logApp(t)
	running := a.searchLog("on")
	late := running().(logMsg) // answered, but delivered after esc
	press(t, a, "esc")
	a.Update(late)
	mustContain(t, a, "Log · HEAD (4)")
	if a.lg.query != "" || a.lg.inSearch() {
		t.Errorf("query = %q, searching = %v", a.lg.query, a.lg.searching)
	}
}

func TestLogSearchSupersededIsStopped(t *testing.T) {
	a, _ := logApp(t)
	old := a.searchLog("on")
	a.searchLog("main")
	m, ok := old().(logMsg)
	if !ok || !errors.Is(m.err, context.Canceled) {
		t.Errorf("superseded search: %+v", m)
	}
}

func TestLogSearchTagJumpClears(t *testing.T) {
	a, _ := logApp(t)
	search(t, a, "feature")
	if strings.Contains(screen(a), "on main") {
		t.Fatalf("not searching:\n%s", screen(a))
	}
	press(t, a, "7", "enter") // v1 is the merge, which the search also matches
	press(t, a, "3")
	search(t, a, "first")
	press(t, a, "7", "enter")
	if a.view != viewLog || a.lg.inSearch() || selectedSubject(t, a) != "merged" {
		t.Errorf("query = %q, err = %q:\n%s", a.lg.shownQuery, a.err, screen(a))
	}
}

func TestLogSearchActionsWithoutHead(t *testing.T) {
	a, dir := logApp(t)

	// Neither search matches HEAD's commit.
	press(t, a, "a")
	search(t, a, "elsewhere")
	press(t, a, "K")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("K on a result: err = %q", a.err)
	}
	press(t, a, "y")
	if a.err != "" || !exists(dir, "d.txt") {
		t.Fatalf("cherry-pick: err = %q", a.err)
	}

	search(t, a, "feature")
	press(t, a, "V")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("V on a result: err = %q", a.err)
	}
	press(t, a, "y")
	if a.err != "" || exists(dir, "b.txt") {
		t.Errorf("revert: err = %q", a.err)
	}
}

// An action is refused when HEAD moved since the search ran.
func TestLogSearchStaleHead(t *testing.T) {
	a, dir := logApp(t)
	search(t, a, "feature")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "moved")
	press(t, a, "V", "y")
	if a.err == "" || !exists(dir, "b.txt") {
		t.Errorf("err = %q", a.err)
	}
}
