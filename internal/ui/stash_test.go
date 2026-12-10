package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alexnakagama/branchy/internal/git"
)

func typeText(t *testing.T, a *App, s string) {
	t.Helper()
	for _, r := range s {
		press(t, a, string(r))
	}
}

func stashCount(t *testing.T, dir string) int {
	t.Helper()
	out := strings.TrimSpace(gitIn(t, dir, "stash", "list"))
	if out == "" {
		return 0
	}
	return len(strings.Split(out, "\n"))
}

func TestStashViewEmptyState(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "4")
	if a.view != viewStash {
		t.Fatal("key 4 must open the stash view")
	}
	mustContain(t, a, "Stashes (0)", "No stashes.", "4 Stash")
}

func TestStashFromStatusWithMessage(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(dir, "new.txt", "u\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "s")
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("s must open the message prompt")
	}
	typeText(t, a, "my work")
	press(t, a, "enter")
	if stashCount(t, dir) != 1 {
		t.Fatal("stash not created")
	}
	if b := readFile(t, dir, "a.txt"); b != "a\n" {
		t.Errorf("work tree not cleaned: %q", b)
	}
	mustContain(t, a, "Working tree clean", "4 Stash (1)")
	press(t, a, "4")
	mustContain(t, a, "Stashes (1)", "Today ─", chip("main")+" my work", "date", "+changed", "Untracked files (1)", "new.txt")
}

func TestStashEmptyMessageAndNothingToStash(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "2", "s", "enter") // clean tree
	if !strings.Contains(a.err, "nothing to stash") || stashCount(t, dir) != 0 {
		t.Errorf("err = %q", a.err)
	}
}

func TestStashPromptRejectsBadMessages(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "s")
	v := a.modal.prompt.Validate
	for _, bad := range []string{"a\x1b[2J", "two\nlines", strings.Repeat("x", 201)} {
		if v(bad) == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
	if v("-fine") != nil || v("") != nil {
		t.Error("a leading dash and an empty message are valid")
	}
	press(t, a, "esc")
	if stashCount(t, dir) != 0 {
		t.Error("cancelling must not stash")
	}
}

func TestStashDropDefaultsToCancel(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q", "-m", "keep me")
	press(t, a, "r", "4")
	press(t, a, "d")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("d must open a destructive confirm")
	}
	mustContain(t, a, "Drop stash")
	press(t, a, "enter") // default focus is Cancel
	if a.modal != nil || stashCount(t, dir) != 1 {
		t.Fatal("enter on the default focus must not drop")
	}
	press(t, a, "d", "y")
	if stashCount(t, dir) != 0 {
		t.Error("confirmed drop must delete the stash")
	}
	mustContain(t, a, "No stashes.")
}

func TestStashApplyAndPopKeys(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q")
	press(t, a, "r", "4", "enter")
	if readFile(t, dir, "a.txt") != "changed\n" || stashCount(t, dir) != 1 {
		t.Fatal("enter must apply and keep the stash")
	}
	gitIn(t, dir, "checkout", "--", "a.txt")
	press(t, a, "o")
	if readFile(t, dir, "a.txt") != "changed\n" || stashCount(t, dir) != 0 {
		t.Fatal("o must pop")
	}
}

func TestStashActionsRefusedWhileBusy(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q")
	press(t, a, "r", "4")
	cmd := a.mutate("fetch", time.Second, func(ctxT) error { return nil })
	press(t, a, "o", "enter", "d", "s")
	if a.modal != nil || stashCount(t, dir) != 1 || !strings.Contains(a.err, "busy") {
		t.Errorf("modal=%v err=%q stashes=%d", a.modal, a.err, stashCount(t, dir))
	}
	drain(t, a, cmd)
}

func TestStashConflictedPopShowsBanner(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "stashed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q")
	if err := writeFile(dir, "a.txt", "committed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-qam", "conflicting")
	press(t, a, "r", "4", "o")
	if a.err == "" || stashCount(t, dir) != 1 {
		t.Fatalf("a conflicted pop must fail and keep the stash (err=%q)", a.err)
	}
	mustContain(t, a, "CONFLICTS: 1 conflicted")
}

func TestStashAndSwitchOffer(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	if err := writeFile(dir, "a.txt", "feature\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-qam", "feature change")
	gitIn(t, dir, "switch", "-q", "main")
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "1") // loads the dirty status
	if b, _ := a.br.selected(); b.Name != "feature" {
		t.Fatalf("selected %q", b.Name)
	}
	press(t, a, "enter")
	if a.err == "" || a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("a failed switch on a dirty tree must offer a stash (err=%q)", a.err)
	}
	mustContain(t, a, "Stash changes")
	press(t, a, "n")
	if stashCount(t, dir) != 0 || readFile(t, dir, "a.txt") != "dirty\n" {
		t.Fatal("declining must change nothing")
	}

	press(t, a, "enter", "y")
	if got := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); got != "feature" {
		t.Errorf("current = %q", got)
	}
	if stashCount(t, dir) != 1 {
		t.Error("changes must be in a stash")
	}
	if a.modal != nil {
		t.Error("no second offer after success")
	}
}

func TestNoStashOfferOnCleanTree(t *testing.T) {
	a, dir := startApp(t)
	wt := t.TempDir() + "/wt"
	gitIn(t, dir, "worktree", "add", "-q", wt, "feature") // feature is now busy elsewhere
	press(t, a, "r", "1", "enter")
	if a.err == "" {
		t.Fatal("switching to a branch checked out elsewhere must fail")
	}
	if a.modal != nil {
		t.Error("a clean tree must not be offered a stash")
	}
}

func TestStashAndSwitchKeepsStashWhenSwitchFails(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	a.offerStashAndSwitch(&stashOffer{target: "feature", retry: func(context.Context) error { return errors.New("still failing") }})
	press(t, a, "y")
	if stashCount(t, dir) != 1 {
		t.Fatal("the stash must stay")
	}
	if !strings.Contains(a.err, "stashed") || !strings.Contains(a.err, "still failing") {
		t.Errorf("err = %q", a.err)
	}
	if readFile(t, dir, "a.txt") != "a\n" {
		t.Error("it must never auto-pop")
	}
}

func TestStashHostileTextIsSanitized(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q", "-m", "evil \x1b]0;pwn\x07 msg")
	press(t, a, "r", "4")
	if s := a.View().Content; strings.Contains(s, "\x1b]0") || strings.Contains(s, "\x07") {
		t.Errorf("escape sequence reached the screen: %q", s)
	}
	mustContain(t, a, "evil ?]0;pwn? msg")
}

func TestStashDaySeparators(t *testing.T) {
	var v stashView
	v.list.setHeight(10)
	stash := func(hash string, age time.Duration) git.Stash {
		return git.Stash{Hash: hash, Short: hash, Branch: "main", Message: "m " + hash, Date: time.Now().Add(-age)}
	}
	v.set([]git.Stash{stash("aaa", 0), stash("bbb", 10*24*time.Hour)})
	if len(v.rows) != 4 || v.rows[0].day != "Today" || v.rows[2].day == "" || v.list.count() != 2 {
		t.Fatalf("rows = %+v, count %d", v.rows, v.list.count())
	}
	v.list.step(1)
	if s, ok := v.selected(); !ok || s.Hash != "bbb" {
		t.Fatalf("selected = %+v, %v", s, ok)
	}
	// A newer stash shifts the rows; the selection stays on its hash.
	v.set(append([]git.Stash{stash("ccc", 0)}, v.stashes...))
	if s, ok := v.selected(); !ok || s.Hash != "bbb" {
		t.Errorf("after refresh: %+v, %v", s, ok)
	}
}

// Dropping the last stash of a day moves on to the older one, not back up.
func TestStashSelectionAfterDropCrossesDay(t *testing.T) {
	var v stashView
	v.list.setHeight(10)
	now := time.Now()
	s0 := git.Stash{Hash: "s0", Date: now}
	s1 := git.Stash{Hash: "s1", Date: now}
	s2 := git.Stash{Hash: "s2", Date: now.AddDate(0, 0, -1)}
	v.set([]git.Stash{s0, s1, s2})
	v.list.step(1)
	v.set([]git.Stash{s0, s2})
	if s, ok := v.selected(); !ok || s.Hash != "s2" {
		t.Errorf("selected = %+v, want s2", s)
	}
	v.set([]git.Stash{s0})
	if s, ok := v.selected(); !ok || s.Hash != "s0" {
		t.Errorf("selected = %+v, want s0", s)
	}
}
