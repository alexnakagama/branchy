package ui

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// bareRemote adds an empty bare repository to dir as the remote name.
func bareRemote(t *testing.T, dir, name string) string {
	t.Helper()
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", "--initial-branch=main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	gitIn(t, dir, "remote", "add", name, bare)
	return bare
}

// remoteApp is startApp with main pushed to origin (and as origin/topic).
func remoteApp(t *testing.T) (a *App, dir, bare string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir = testRepo(t)
	bare = bareRemote(t, dir, "origin")
	gitIn(t, dir, "push", "-q", "origin", "main", "main:topic")
	a = New(dir)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(t, a, a.Init())
	return a, dir, bare
}

// replaceText replaces the text of the open prompt.
func replaceText(t *testing.T, a *App, s string) {
	t.Helper()
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("no prompt open")
	}
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}) // clear to start
	drain(t, a, cmd)
	for _, r := range s {
		press(t, a, string(r))
	}
}

func TestDeleteRemoteBranchFlow(t *testing.T) {
	a, _, bare := remoteApp(t)
	selectBranch(t, a, "origin/topic")
	b, _ := a.br.selected()

	press(t, a, "D")
	if a.modal != nil || !strings.Contains(a.err, "local only") {
		t.Fatalf("D: modal=%v err=%q", a.modal, a.err)
	}
	press(t, a, "d")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("d must open a confirm")
	}
	mustContain(t, a, "Delete origin/topic ON THE REMOTE?", b.Hash)
	press(t, a, "enter") // default focus is Cancel
	if a.modal != nil || gitIn(t, bare, "for-each-ref", "refs/heads/topic") == "" {
		t.Fatal("enter must cancel")
	}

	press(t, a, "d", "y")
	if got := gitIn(t, bare, "for-each-ref", "refs/heads/topic"); got != "" {
		t.Errorf("still on the remote: %q (err %q)", got, a.err)
	}
	for _, x := range a.br.branches {
		if x.Name == "origin/topic" {
			t.Error("origin/topic still listed")
		}
	}
	if !strings.Contains(a.info, b.Hash) {
		t.Errorf("info = %q, want the hash", a.info)
	}
}

func TestUpstreamSetAndUnset(t *testing.T) {
	a, dir, _ := remoteApp(t)
	selectBranch(t, a, "feature")

	press(t, a, "u")
	// The prefill origin/feature does not exist, so enter keeps the prompt.
	mustContain(t, a, "origin/feature")
	press(t, a, "enter")
	if a.modal == nil {
		t.Fatal("a missing remote branch must keep the prompt open")
	}
	replaceText(t, a, "origin/topic")
	press(t, a, "enter")
	mustMatch(t, a, `upstream\s+origin/topic`)

	press(t, a, "u")
	replaceText(t, a, "")
	press(t, a, "enter")
	if b, _ := a.br.selected(); b.Name != "feature" || b.Upstream != "" || a.err != "" {
		t.Errorf("after unset: %+v err=%q", b, a.err)
	}
	if regexp.MustCompile(`upstream\s+origin/topic`).MatchString(screen(a)) {
		t.Error("detail pane still shows the upstream")
	}
	if out := gitIn(t, dir, "for-each-ref", "--format=%(upstream)", "refs/heads/feature"); strings.TrimSpace(out) != "" {
		t.Errorf("upstream = %q", out)
	}

	// Clearing a branch that has no upstream is harmless.
	press(t, a, "u")
	replaceText(t, a, "")
	press(t, a, "enter")
	if a.err != "" {
		t.Errorf("err=%q info=%q", a.err, a.info)
	}

	selectBranch(t, a, "origin/topic")
	press(t, a, "u")
	if a.modal != nil || !strings.Contains(a.err, "only local") {
		t.Errorf("remote branch: err=%q", a.err)
	}
}

func TestPushPicksRemote(t *testing.T) {
	a, dir := startIsolated(t)
	origin := bareRemote(t, dir, "origin")
	upstream := bareRemote(t, dir, "upstream")

	press(t, a, "P")
	if a.modal == nil || a.modal.prompt == nil || a.err != "" {
		t.Fatalf("P must ask for a remote: err=%q", a.err)
	}
	mustContain(t, a, "which remote?", "origin, upstream")
	press(t, a, "enter")
	if a.modal == nil {
		t.Fatal("empty input must keep the prompt open")
	}
	replaceText(t, a, "upstream")
	press(t, a, "enter")
	if got := strings.TrimSpace(gitIn(t, dir, "rev-parse", "--abbrev-ref", "main@{upstream}")); got != "upstream/main" {
		t.Errorf("upstream = %q (err %q)", got, a.err)
	}
	if gitIn(t, upstream, "for-each-ref") == "" || gitIn(t, origin, "for-each-ref") != "" {
		t.Error("pushed to the wrong remote")
	}
}

func TestForcePushDoesNotPickRemote(t *testing.T) {
	a, dir := startIsolated(t)
	bareRemote(t, dir, "origin")
	bareRemote(t, dir, "upstream")
	press(t, a, "F", "y")
	if a.modal != nil || !strings.Contains(a.err, "several remotes") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestPromptSafe(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"origin/main":            "origin/main",
		"origin/x\u00a0":         "?",
		"origin/a\u202eb":        "?",
		strings.Repeat("a", 256): "?",
	} {
		if got := promptSafe(in); got != want {
			t.Errorf("promptSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
