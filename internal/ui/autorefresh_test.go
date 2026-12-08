package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// autoApp is startApp with auto-refresh on.
func autoApp(t *testing.T) (*App, string) {
	t.Helper()
	autoRefresh = true
	t.Cleanup(func() { autoRefresh = false })
	return startApp(t)
}

// pollOnce does what a tick does, without waiting for one: it polls, and
// loads whatever the poll asks to be refreshed.
func pollOnce(t *testing.T, a *App) {
	t.Helper()
	cmd := a.onAutoTick(autoTickMsg{a.auto.tickGen})
	if cmd == nil {
		t.Fatal("the tick was dropped")
	}
	m, ok := runWithTimeout(cmd).(pollMsg)
	if !ok {
		return // gated: only the next tick was scheduled
	}
	_, next := a.Update(m)
	drain(t, a, next)
}

func TestAutoRefreshNoticesOutsideCommit(t *testing.T) {
	a, dir := autoApp(t)
	seq := a.seq
	pollOnce(t, a)
	if a.seq != seq {
		t.Fatal("refreshed with nothing changed")
	}
	gitIn(t, dir, "branch", "outside")
	pollOnce(t, a)
	if a.seq != seq+1 {
		t.Fatalf("seq = %d, want %d", a.seq, seq+1)
	}
	mustContain(t, a, "outside")
	pollOnce(t, a)
	if a.seq != seq+1 {
		t.Error("refreshed again for the same change")
	}
}

func TestAutoRefreshSettlesAfterTheListChanges(t *testing.T) {
	a, dir := autoApp(t)
	press(t, a, "2")
	if err := writeFile(dir, "new.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	pollOnce(t, a) // a new file is only seen by the status poll
	mustContain(t, a, "new.txt")
	seq := a.seq
	pollOnce(t, a)
	if a.seq != seq {
		t.Error("a changed file list refreshed twice")
	}
}

func TestAutoRefreshStatusEdit(t *testing.T) {
	a, dir := autoApp(t)
	if err := writeFile(dir, "a.txt", "first edit\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2")
	mustContain(t, a, "first edit")
	// Blurred, so only the stamps can see it: the status stays "modified".
	a.Update(tea.BlurMsg{})
	if err := writeFile(dir, "a.txt", "second, longer edit\n"); err != nil {
		t.Fatal(err)
	}
	pollOnce(t, a)
	mustContain(t, a, "second, longer edit")
}

func TestAutoRefreshStatusPollNeedsFocus(t *testing.T) {
	a, dir := autoApp(t)
	press(t, a, "2")
	a.Update(tea.BlurMsg{})
	// An untracked file changes nothing under .git and was not listed.
	if err := writeFile(dir, "new.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	pollOnce(t, a)
	if strings.Contains(screen(a), "new.txt") {
		t.Fatal("ran git status while blurred")
	}
	_, cmd := a.Update(tea.FocusMsg{})
	drain(t, a, cmd)
	mustContain(t, a, "new.txt")
}

func TestAutoRefreshWaitsForDialogs(t *testing.T) {
	a, dir := autoApp(t)
	for _, open := range []string{"n", "?"} {
		press(t, a, open)
		if a.quiet() {
			t.Fatalf("quiet with %q open", open)
		}
		name := map[string]string{"n": "by-n", "?": "by-help"}[open]
		gitIn(t, dir, "branch", name)
		seq := a.seq
		pollOnce(t, a)
		if _, cmd := a.Update(tea.FocusMsg{}); cmd != nil || a.seq != seq {
			t.Fatalf("refreshed with %q open", open)
		}
		press(t, a, "esc")
		pollOnce(t, a)
		mustContain(t, a, name)
	}
}

func TestAutoRefreshDropsPollAnsweredUnderADialog(t *testing.T) {
	a, dir := autoApp(t)
	gitIn(t, dir, "branch", "outside")
	m, ok := runWithTimeout(a.onAutoTick(autoTickMsg{a.auto.tickGen})).(pollMsg)
	if !ok {
		t.Fatal("no poll")
	}
	press(t, a, "n")
	seq := a.seq
	if a.onPoll(m) == nil {
		t.Error("the ticking stopped")
	}
	if a.seq != seq {
		t.Error("refreshed under a dialog")
	}
}

func TestAutoRefreshWaitsForLoadsInFlight(t *testing.T) {
	a, dir := autoApp(t)
	a.refresh() // never answered
	gitIn(t, dir, "branch", "outside")
	seq := a.seq
	pollOnce(t, a)
	if _, cmd := a.Update(tea.FocusMsg{}); cmd != nil || a.seq != seq {
		t.Error("superseded a refresh still running")
	}
}

func TestAutoRefreshStaleTickIsDropped(t *testing.T) {
	a, _ := autoApp(t)
	if a.onAutoTick(autoTickMsg{a.auto.tickGen - 1}) != nil {
		t.Error("stale tick scheduled work")
	}
}

func TestAutoRefreshKeepsStashSelection(t *testing.T) {
	a, dir := autoApp(t)
	stash := func(msg string) {
		t.Helper()
		if err := writeFile(dir, "a.txt", msg+"\n"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "stash", "push", "-q", "-m", msg)
	}
	stash("older")
	press(t, a, "r", "4")
	stash("newer")
	pollOnce(t, a)
	i := a.sh.list.selected()
	if i < 0 || !strings.Contains(a.sh.stashes[i].Message, "older") {
		t.Errorf("selection moved to %d of %+v", i, a.sh.stashes)
	}
}

func TestAutoRefreshKeepsHunkScroll(t *testing.T) {
	a, dir := autoApp(t)
	long := strings.Repeat("line\n", 200)
	if err := writeFile(dir, "a.txt", long); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "tab", "G")
	offset := a.dt.vp.YOffset()
	if offset == 0 {
		t.Fatal("the diff did not scroll")
	}
	_, cmd := a.Update(tea.FocusMsg{})
	drain(t, a, cmd)
	if got := a.dt.vp.YOffset(); got != offset || !a.detailFocus {
		t.Errorf("offset = %d, focus %v; want %d, true", got, a.detailFocus, offset)
	}
}

func TestAutoRefreshOff(t *testing.T) {
	a, _ := startApp(t)
	if a.View().ReportFocus {
		t.Error("focus reporting on")
	}
	if _, cmd := a.Update(tea.FocusMsg{}); cmd != nil {
		t.Error("focus refreshed")
	}
	for v, want := range map[string]bool{"off": false, "": true, "on": true} {
		SetAutoRefresh(v)
		if autoRefresh != want {
			t.Errorf("SetAutoRefresh(%q): %v", v, autoRefresh)
		}
	}
	autoRefresh = false
}

// numbered is a 60-line file with the given lines replaced.
func numbered(changes map[int]string) string {
	var b strings.Builder
	for i := range 60 {
		if s, ok := changes[i]; ok {
			b.WriteString(s + "\n")
		} else {
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	return b.String()
}

func TestAutoRefreshKeepsTheSelectedHunk(t *testing.T) {
	a, dir := autoApp(t)
	edit := func(changes map[int]string) {
		t.Helper()
		if err := writeFile(dir, "a.txt", numbered(changes)); err != nil {
			t.Fatal(err)
		}
	}
	selected := func() string {
		t.Helper()
		_, p, refusal := a.hunkTarget()
		if refusal != "" {
			t.Fatal(refusal)
		}
		return hunkBody(p.Hunks[a.st.hunk.sel])
	}
	edit(nil)
	gitIn(t, dir, "commit", "-q", "-am", "numbered")
	edit(map[int]string{20: "second", 40: "third"})
	press(t, a, "r", "2", "tab", "n")
	if !strings.Contains(selected(), "+third") {
		t.Fatalf("selected %q", selected())
	}

	// A hunk appears above: the selection must stay on the same change.
	edit(map[int]string{2: "outside edit", 20: "second", 40: "third"})
	pollOnce(t, a)
	if !a.hunkMode() || !strings.Contains(selected(), "+third") {
		t.Fatalf("after an edit above: mode %v, %q", a.hunkMode(), selected())
	}

	// The selected hunk changes: leave hunk mode, so no key can hit another.
	edit(map[int]string{2: "outside edit", 20: "second", 40: "rewritten outside"})
	pollOnce(t, a)
	if a.detailFocus {
		t.Error("still in hunk mode on a hunk that changed")
	}
}

func TestHunkActionMovesToTheNextHunk(t *testing.T) {
	a, dir := autoApp(t)
	if err := writeFile(dir, "a.txt", numbered(nil)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-q", "-am", "numbered")
	if err := writeFile(dir, "a.txt", numbered(map[int]string{2: "first", 20: "second"})); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "tab", "space")
	if !a.hunkMode() || !strings.Contains(a.st.hunk.body, "+second") {
		t.Errorf("mode %v, selected %q", a.hunkMode(), a.st.hunk.body)
	}
}

func TestAutoRefreshFileEditReadsOnlyStatus(t *testing.T) {
	a, dir := autoApp(t)
	if err := writeFile(dir, "a.txt", "edit\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	lg, stamp := a.lg.seq, a.auto.stamp
	if err := writeFile(dir, "a.txt", "a longer edit\n"); err != nil {
		t.Fatal(err)
	}
	seq := a.seq
	pollOnce(t, a)
	if a.seq == seq || a.lg.seq != lg || a.auto.stamp != stamp {
		t.Errorf("seq %d->%d, log %d->%d", seq, a.seq, lg, a.lg.seq)
	}
}
