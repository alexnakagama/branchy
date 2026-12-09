package ui

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestStartupLoadsBranches(t *testing.T) {
	a, _ := startApp(t)
	mustContain(t, a, "Branches (2)", "Local", icons.current+"  main", "feature")
	if a.br.head != "main" {
		t.Errorf("head = %q", a.br.head)
	}
}

func TestSwitchBranchWithEnter(t *testing.T) {
	a, dir := startApp(t)
	if b, _ := a.br.selected(); b.Name != "feature" {
		t.Fatalf("selected %q", b.Name)
	}
	press(t, a, "enter")
	if got := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); got != "feature" {
		t.Errorf("current = %q", got)
	}
	if a.busy != "" {
		t.Error("busy not cleared")
	}
}

func TestDeleteNeedsConfirm(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "k") // select feature
	press(t, a, "d")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("d must open a confirm modal")
	}
	mustContain(t, a, "Delete branch feature?")
	if !strings.Contains(gitIn(t, dir, "branch"), "feature") {
		t.Fatal("branch deleted before confirmation")
	}
	press(t, a, "n")
	if a.modal != nil || !strings.Contains(gitIn(t, dir, "branch"), "feature") {
		t.Fatal("cancel must keep the branch")
	}
	press(t, a, "d", "y")
	if strings.Contains(gitIn(t, dir, "branch"), "feature") {
		t.Error("branch not deleted after confirm")
	}
}

func TestDestructiveConfirmDefaultsToCancel(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "k", "d", "enter") // enter on the default focus
	if !strings.Contains(gitIn(t, dir, "branch"), "feature") {
		t.Error("enter on a destructive confirm must cancel by default")
	}
	if a.modal != nil {
		t.Error("modal should be closed")
	}
}

func TestCannotDeleteCurrentOrRemote(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "j", "d") // main is current
	if a.modal != nil || !strings.Contains(a.err, "checked-out") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestNewBranchPromptValidation(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "n")
	press(t, a, "-", "x")
	press(t, a, "enter")
	if a.modal == nil {
		t.Fatal("invalid name must keep the prompt open")
	}
	press(t, a, "esc")
	if a.modal != nil {
		t.Fatal("esc must close prompt")
	}
	press(t, a, "n", "t", "o", "p", "i", "c", "enter")
	if got := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); got != "topic" {
		t.Errorf("current = %q", got)
	}
}

func TestStageCommitFlow(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "config", "core.hooksPath", "/dev/null")
	if err := writeFile(dir, "b.txt", "hello\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2")
	mustContain(t, a, "b.txt", "Untracked · 1")

	press(t, a, "c")
	if a.modal != nil || !strings.Contains(a.err, "nothing staged") {
		t.Fatalf("commit with nothing staged: modal=%v err=%q", a.modal, a.err)
	}
	press(t, a, "space")
	mustContain(t, a, "Staged · 1")
	press(t, a, "c")
	if a.modal == nil || a.modal.editor == nil {
		t.Fatal("c must open the editor")
	}
	for _, r := range "add b" {
		press(t, a, string(r))
	}
	press(t, a, "ctrl+s")
	if got := strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s")); got != "add b" {
		t.Errorf("last commit = %q", got)
	}
	mustContain(t, a, "Working tree clean")
}

func TestDiscardNeedsConfirm(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "x")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("x must ask for confirmation")
	}
	press(t, a, "esc")
	if b := readFile(t, dir, "a.txt"); b != "changed\n" {
		t.Fatalf("file touched without confirmation: %q", b)
	}
	press(t, a, "x", "y")
	if b := readFile(t, dir, "a.txt"); b != "a\n" {
		t.Errorf("discard did not restore: %q", b)
	}
}

func TestForcePushAndAbortNeedConfirm(t *testing.T) {
	a, dir, _ := remoteApp(t)
	gitIn(t, dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	gitIn(t, dir, "commit", "-q", "--amend", "-m", "reworded")
	press(t, a, "F")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("F must open a destructive confirm")
	}
	press(t, a, "n")
	press(t, a, "X")
	if a.modal != nil || !strings.Contains(a.info, "nothing to abort") {
		t.Errorf("X with nothing in progress: modal=%v info=%q", a.modal, a.info)
	}
}

func TestOneMutationAtATime(t *testing.T) {
	a, _ := startApp(t)
	cmd := a.mutate("first", time.Second, func(ctxT) error { return nil })
	if cmd == nil || a.busy != "first" {
		t.Fatal("first op should start")
	}
	if second := a.mutate("second", time.Second, func(ctxT) error { return nil }); second != nil {
		t.Error("second op must be refused while busy")
	}
	if !strings.Contains(a.err, "busy") {
		t.Errorf("err = %q", a.err)
	}
	press(t, a, "n")
	if a.modal != nil {
		t.Error("prompt must not open while busy")
	}
	drain(t, a, cmd)
	if a.busy != "" {
		t.Error("busy should clear when the op ends")
	}
}

func TestStaleResultsAreDropped(t *testing.T) {
	a, _ := startApp(t)
	old := a.seq
	a.refresh() // bumps seq
	a.Update(branchesMsg{seq: old, err: nil})
	if len(a.br.branches) == 0 {
		t.Error("stale branchesMsg replaced the list")
	}
	a.dt.key, a.dtGen = "current", 5
	a.Update(detailMsg{key: "old", gen: 5, res: detailResult{text: "stale key"}})
	a.Update(detailMsg{key: "current", gen: 4, res: detailResult{text: "stale gen"}})
	if v := a.dt.vp.View(); strings.Contains(v, "stale key") || strings.Contains(v, "stale gen") {
		t.Error("stale detail shown")
	}
	_, cmd := a.Update(detailMsg{key: "current", gen: 5, res: detailResult{text: "fresh"}})
	drain(t, a, cmd)
	if !strings.Contains(a.dt.vp.View(), "fresh") {
		t.Error("current detail not shown")
	}
}

func TestHostileTextIsSanitized(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "x\x1b[2Jy.txt", "hi\x1b[31m\n"); err != nil {
		t.Skipf("fs rejects name: %v", err)
	}
	press(t, a, "r", "2")
	mustContain(t, a, "x?[2Jy.txt") // the escape byte is shown as '?'
	if s := a.View().Content; strings.ContainsAny(s, "\x07") || strings.Contains(s, "\x1b]0") || strings.Contains(s, "\x1b[2J") {
		t.Errorf("escape sequence reached the screen: %q", s)
	}
}

func TestTabAndHelp(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "tab")
	if !a.detailFocus {
		t.Error("tab should focus the detail pane")
	}
	press(t, a, "tab", "?")
	if !a.help {
		t.Fatal("? should open help")
	}
	mustContain(t, a, "Branches", "press any key")
	press(t, a, "x")
	if a.help {
		t.Error("any key closes help")
	}
}

func TestFilter(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "/", "f", "e", "a")
	if n := len(a.br.list.idx); n != 1 {
		t.Fatalf("filter matched %d", n)
	}
	// Letters typed while filtering must not trigger commands (q would quit).
	press(t, a, "q")
	if a.br.list.filter != "feaq" {
		t.Errorf("filter = %q", a.br.list.filter)
	}
	press(t, a, "esc")
	if a.br.list.filter != "" || len(a.br.list.idx) != 3 /* the heading and both */ {
		t.Error("esc must clear the filter")
	}
}

func TestQuitCancelsContext(t *testing.T) {
	a, _ := startApp(t)
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q must quit")
	}
	if a.ctx.Err() == nil {
		t.Error("context should be cancelled on quit")
	}
}

func TestStagingConflictedFileAsksFirst(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	if err := writeFile(dir, "a.txt", "feature\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-qam", "feature change")
	gitIn(t, dir, "switch", "-q", "main")
	if err := writeFile(dir, "a.txt", "main\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-qam", "main change")
	exec.Command("git", "-C", dir, "merge", "feature").Run() // conflicts on purpose
	press(t, a, "r", "2")
	mustContain(t, a, "MERGE IN PROGRESS", "conflict")
	press(t, a, "space")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("staging a conflicted file must ask first")
	}
	press(t, a, "n")
	if st := gitIn(t, dir, "status", "--porcelain"); !strings.HasPrefix(st, "UU") {
		t.Errorf("file was staged without confirmation: %q", st)
	}
}

func TestBranchDetailShowsChangedVsBase(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "topic")
	if err := writeFile(dir, "b.txt", "b\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "b.txt")
	gitIn(t, dir, "commit", "-q", "-m", "add b")
	gitIn(t, dir, "switch", "-q", "-")
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	press(t, a, "r")
	selectBranch(t, a, "topic")
	mustContain(t, a, "Commits not in HEAD", "add b", "+1", "across 1 files")
}
