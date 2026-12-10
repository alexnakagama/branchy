package ui

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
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
	press(t, a, "F")
	if a.modal != nil || !strings.Contains(a.err, "no upstream") {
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

// tracked is remoteApp with origin/main as the upstream of main.
func tracked(t *testing.T) (a *App, dir, bare string) {
	t.Helper()
	a, dir, bare = remoteApp(t)
	gitIn(t, dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	gitIn(t, dir, "config", "core.hooksPath", "/dev/null")
	press(t, a, "r")
	return a, dir, bare
}

// pushFromElsewhere adds a commit to the bare remote from a second clone.
func pushFromElsewhere(t *testing.T, bare, msg string) {
	t.Helper()
	other := t.TempDir()
	gitIn(t, other, "clone", "-q", bare, ".")
	gitIn(t, other, "config", "user.name", "Other")
	gitIn(t, other, "config", "user.email", "o@example.com")
	commitIn(t, other, "theirs.txt", "theirs.txt\n", msg)
	gitIn(t, other, "push", "-q", "origin", "main")
}

func TestPushSaysWhatItSent(t *testing.T) {
	a, dir, _ := tracked(t)
	commitIn(t, dir, "b.txt", "b.txt\n", "second")
	press(t, a, "P")
	if a.info != "pushed 1 commit to origin/main" || a.err != "" {
		t.Errorf("info=%q err=%q", a.info, a.err)
	}
	mustContain(t, a, "pushed 1 commit to origin/main")
	press(t, a, "P")
	if a.info != "already up to date" {
		t.Errorf("info=%q", a.info)
	}
}

func TestRejectedPushOffersRebase(t *testing.T) {
	a, dir, bare := tracked(t)
	pushFromElsewhere(t, bare, "their work")
	commitIn(t, dir, "mine.txt", "mine.txt\n", "my work")
	press(t, a, "r", "P")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("no confirm: err=%q info=%q", a.err, a.info)
	}
	mustContain(t, a, "Rebase main onto origin/main?")
	press(t, a, "n")
	if a.modal != nil || a.br.rebaseOnto != "" || a.br.askRemote {
		t.Errorf("flags left: onto=%q ask=%v", a.br.rebaseOnto, a.br.askRemote)
	}
	// A later fetch must not bring the confirm back.
	press(t, a, "f")
	if a.modal != nil {
		t.Fatal("fetch reopened the rebase confirm")
	}
	press(t, a, "P", "y")
	if a.err != "" {
		t.Fatalf("rebase: %s", a.err)
	}
	if got := gitIn(t, bare, "log", "-1", "--format=%s", "main"); strings.TrimSpace(got) != "their work" {
		t.Errorf("rebase must not push: remote at %q", got)
	}
	press(t, a, "P")
	if a.info != "pushed 1 commit to origin/main" {
		t.Errorf("info=%q err=%q", a.info, a.err)
	}
}

func TestRejectedPushWithLocalChanges(t *testing.T) {
	a, dir, bare := tracked(t)
	pushFromElsewhere(t, bare, "their work")
	commitIn(t, dir, "mine.txt", "mine.txt\n", "my work")
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "P")
	if a.modal != nil || !strings.Contains(a.err, "push rejected") || !strings.Contains(a.err, "stash") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestForcePushConfirmListsCommits(t *testing.T) {
	a, dir, bare := tracked(t)
	pushFromElsewhere(t, bare, "their work")
	commitIn(t, dir, "mine.txt", "mine.txt\n", "my work")
	press(t, a, "f", "F")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatalf("no destructive confirm: err=%q", a.err)
	}
	mustContain(t, a, "Force push main", "to origin/main?", "OVERWRITES 1 commit", "Other: their work", "my work")
	press(t, a, "enter") // default focus is Cancel
	if got := gitIn(t, bare, "log", "-1", "--format=%s", "main"); strings.TrimSpace(got) != "their work" {
		t.Fatalf("enter must cancel: remote at %q", got)
	}
	press(t, a, "F", "y")
	if got := gitIn(t, bare, "log", "-1", "--format=%s", "main"); strings.TrimSpace(got) != "my work" {
		t.Errorf("remote at %q (err %q)", got, a.err)
	}
	if !strings.Contains(a.info, "overwrote 1 commit") {
		t.Errorf("info=%q", a.info)
	}
}

func TestForceTextFitsSmallScreens(t *testing.T) {
	var commits []git.Commit
	for range 20 {
		commits = append(commits, git.Commit{Short: "abc1234", Author: "A\x1b[2J", Subject: strings.Repeat("long ", 40)})
	}
	plan := git.ForcePlan{Branch: "main", Tracking: "refs/remotes/origin/main",
		Overwritten: commits, OverwrittenTotal: 60, Outgoing: commits, OutgoingTotal: 20}
	for _, size := range [][2]int{{minWidth, minHeight}, {100, 30}, {200, 60}} {
		// As the modal sizes it: the header and footer, then the box around
		// the body.
		w, h := min(size[0]-8, 90), size[1]-10
		text := ansi.Strip(forceText(plan).render(w, h))
		if n := strings.Count(text, "\n") + 1; n > h {
			t.Errorf("%v: %d lines:\n%s", size, n, text)
		}
		for _, want := range []string{"OVERWRITES 60 commits", "abc1234", "Sends 20 commits"} {
			if !strings.Contains(text, want) {
				t.Errorf("%v: missing %q:\n%s", size, want, text)
			}
		}
		if strings.Contains(text, "\x1b") {
			t.Errorf("%v:\n%s", size, text)
		}
		for _, l := range strings.Split(text, "\n") {
			if displayWidth(l) > w {
				t.Errorf("%v: line too wide: %q", size, l)
			}
		}
	}
	// With room for everything, each side lists its cap and counts the rest.
	text := ansi.Strip(forceText(plan).render(90, 50))
	for _, want := range []string{"… 55 more", "… 15 more"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}
}

// The target of a force push is never cut off, even on the smallest screen.
func TestForceTextKeepsLongNames(t *testing.T) {
	branch := "feature/" + strings.Repeat("x", 40) + "-end"
	commits := []git.Commit{{Short: "abc1234", Author: "A", Subject: "s"}}
	plan := git.ForcePlan{Branch: branch, Tracking: "refs/remotes/origin/" + branch,
		Overwritten: commits, OverwrittenTotal: 9, Outgoing: commits, OutgoingTotal: 9}
	text := ansi.Strip(forceText(plan).render(minWidth-8, minHeight-10))
	flat := strings.ReplaceAll(text, "\n", "")
	if strings.Count(flat, branch) != 2 || !strings.Contains(flat, "to origin/"+branch+"?") {
		t.Errorf("names cut:\n%s", text)
	}
	// Even with no row to spare, one overwritten commit stays in sight.
	if !strings.Contains(text, "abc1234") {
		t.Errorf("no overwritten commit:\n%s", text)
	}
	// Absurd names keep both ends.
	got := strings.Join(wrapName("head"+strings.Repeat("y", 500)+"tail", 40), "")
	if displayWidth(got) > 80 || !strings.HasPrefix(got, "head") || !strings.HasSuffix(got, "tail") {
		t.Errorf("got %q", got)
	}
}

func TestRejectedRefusal(t *testing.T) {
	ok := integrateMsg{head: "main", in: git.Integration{Incoming: 1}}
	if got := rejectedRefusal("main", ok); got != "" {
		t.Errorf("good preview refused: %q", got)
	}
	for want, m := range map[string]integrateMsg{
		"no longer checked out": {head: "topic", in: git.Integration{Incoming: 1}},
		"push URL":              {head: "main"},
		"stash first":           {refusal: "stash first"},
	} {
		if got := rejectedRefusal("main", m); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRejectedPushWithFailedFetch(t *testing.T) {
	a, dir, bare := tracked(t)
	pushFromElsewhere(t, bare, "their work")
	commitIn(t, dir, "mine.txt", "mine\n", "my work")
	gitIn(t, dir, "remote", "add", "broken", t.TempDir()+"/missing")
	press(t, a, "r", "P")
	if a.modal != nil || !strings.HasPrefix(a.err, rejectedPrefix) {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
	if a.br.rebaseOnto != "" || a.br.rejected != "" {
		t.Errorf("flags left: %q %q", a.br.rebaseOnto, a.br.rejected)
	}
}
