package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

// fakeForge answers ListPRs with prs and err, counting the calls.
type fakeForge struct {
	calls int
	prs   map[string]forge.PR
	err   error
}

func (f *fakeForge) ListPRs(context.Context) (map[string]forge.PR, error) {
	f.calls++
	return f.prs, f.err
}

// forgeApp is startApp with f as the forge.
func forgeApp(t *testing.T, f *fakeForge) (*App, string) {
	t.Helper()
	dir := testRepo(t)
	a := New(dir)
	a.forge = f
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(t, a, a.Init())
	return a, dir
}

func TestPRLoad(t *testing.T) {
	autoRefresh = true
	t.Cleanup(func() { autoRefresh = false })
	f := &fakeForge{prs: map[string]forge.PR{"feature": {Number: 7}}}
	a, dir := forgeApp(t, f)
	if f.calls != 1 || a.br.prs["feature"].Number != 7 {
		t.Fatalf("startup: calls = %d, prs = %v", f.calls, a.br.prs)
	}
	press(t, a, "r")
	if f.calls != 2 {
		t.Fatalf("after r: calls = %d, want 2", f.calls)
	}
	seq := a.seq
	gitIn(t, dir, "branch", "outside")
	pollOnce(t, a)
	if a.seq == seq {
		t.Fatal("the tick did not refresh")
	}
	if f.calls != 2 {
		t.Errorf("after an auto tick: calls = %d, want 2", f.calls)
	}
}

func TestPRLoadAfterRemoteOps(t *testing.T) {
	f := &fakeForge{}
	a, _ := forgeApp(t, f)
	for _, name := range []string{"fetch", "pull", "push", "force push"} {
		before := f.calls
		_, cmd := a.Update(opDoneMsg{name: name})
		drain(t, a, cmd)
		if f.calls != before+1 {
			t.Errorf("after %s: calls = %d, want %d", name, f.calls, before+1)
		}
	}
	before := f.calls
	_, cmd := a.Update(opDoneMsg{name: "stage"})
	drain(t, a, cmd)
	if f.calls != before {
		t.Errorf("after stage: calls = %d, want %d", f.calls, before)
	}
}

func TestPRLoadFailure(t *testing.T) {
	f := &fakeForge{prs: map[string]forge.PR{"feature": {Number: 7}}}
	a, _ := forgeApp(t, f)

	f.prs, f.err = nil, errors.New("rate limited")
	press(t, a, "r")
	if a.br.prs["feature"].Number != 7 || a.err != "" {
		t.Fatalf("failure: prs = %v, err = %q", a.br.prs, a.err)
	}

	f.err = fmt.Errorf("gh pr: %w", forge.ErrUnavailable)
	press(t, a, "r")
	if len(a.br.prs) != 0 || a.err != "" {
		t.Fatalf("unavailable: prs = %v, err = %q", a.br.prs, a.err)
	}
	calls := f.calls
	press(t, a, "r")
	if f.calls != calls {
		t.Errorf("asked an unavailable forge again: calls = %d, want %d", f.calls, calls)
	}
}

func TestBranchRowPR(t *testing.T) {
	f := &fakeForge{prs: map[string]forge.PR{
		"feature": {Number: 7, State: forge.Open, Checks: forge.Fail},
	}}
	a, _ := forgeApp(t, f)
	mustMatch(t, a, `feature .*#7 ✗`)

	for _, c := range []struct {
		pr   forge.PR
		want string
	}{
		{forge.PR{Number: 1, State: forge.Open}, "[#1]"},
		{forge.PR{Number: 2, State: forge.Open, Checks: forge.Pass}, "[#2 ✓]"},
		{forge.PR{Number: 3, State: forge.Open, Draft: true, Checks: forge.Pending}, "[#3 draft ●]"},
		{forge.PR{Number: 4, State: forge.Merged}, "[#4 merged]"},
		{forge.PR{Number: 5, State: forge.Closed, Draft: true}, "[#5 closed]"},
	} {
		was := monochrome
		monochrome = true
		got := ansi.Strip(prPill(c.pr))
		monochrome = was
		if got != c.want {
			t.Errorf("prPill(%+v) = %q, want %q", c.pr, got, c.want)
		}
	}

	// A remote branch of the same name has no pill of its own.
	if _, ok := a.br.prOf(git.Branch{Name: "feature", Remote: "origin"}); ok {
		t.Error("a remote branch got a pull request")
	}
}

func TestBranchDetailPR(t *testing.T) {
	f := &fakeForge{}
	a, _ := forgeApp(t, f)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	// "feature", the first branch listed, is selected.
	if strings.Contains(screen(a), "pull request") {
		t.Fatal("a PR block without a PR")
	}
	// The pane redraws when the pull requests arrive, with no key pressed on it.
	f.prs = map[string]forge.PR{"feature": {
		Number: 7, Title: "Add the thing\x1b[2J", URL: "https://example.com/pull/7",
		State: forge.Open, Review: "CHANGES_REQUESTED", Checks: forge.Pass,
	}}
	press(t, a, "r")
	mustContain(t, a, "#7 open", "Add the thing", "changes requested", "passing", "https://example.com/pull/7")
	if strings.Contains(a.View().Content, "\x1b[2J") {
		t.Error("the title was not sanitized")
	}
}

func TestOpenPRKey(t *testing.T) {
	var opened []string
	var fail error
	was := openURL
	openURL = func(url string) error {
		opened = append(opened, url)
		return fail
	}
	t.Cleanup(func() { openURL = was })
	a, _ := forgeApp(t, &fakeForge{prs: map[string]forge.PR{"feature": {Number: 7, URL: "https://example.com/pull/7"}}})
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 40})

	mustContain(t, a, "open PR")
	press(t, a, "o") // feature, the first branch listed
	if len(opened) != 1 || opened[0] != "https://example.com/pull/7" || a.info != "opened #7" {
		t.Fatalf("on feature: opened = %v, info = %q", opened, a.info)
	}

	press(t, a, "j") // main
	if strings.Contains(screen(a), "open PR") {
		t.Error("hint shown for a branch without a PR")
	}
	press(t, a, "o")
	if len(opened) != 1 || a.info != "no PR for main" {
		t.Fatalf("on main: opened = %v, info = %q", opened, a.info)
	}

	press(t, a, "k")
	fail = errors.New("no browser")
	press(t, a, "o")
	if a.err != "no browser" {
		t.Errorf("failure: err = %q", a.err)
	}
}
