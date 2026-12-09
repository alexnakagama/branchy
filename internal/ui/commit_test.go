package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// stagedApp is an app in the Status view with a staged file.
func stagedApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	gitIn(t, dir, "config", "core.hooksPath", "/dev/null")
	if err := writeFile(dir, "b.txt", "one\ntwo\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "b.txt")
	press(t, a, "r", "2")
	return a, dir
}

func editorValue(t *testing.T, a *App) string {
	t.Helper()
	if a.modal == nil || a.modal.editor == nil {
		t.Fatalf("no editor: err=%q", a.err)
	}
	return a.modal.editor.Value()
}

// editorBox is the editor modal alone, without the screen behind it.
func editorBox(t *testing.T, a *App) string {
	t.Helper()
	editorValue(t, a)
	return ansi.Strip(a.modal.editor.View(theme, 100, 40))
}

// lineWith is the first line of s that contains sub, or "".
func lineWith(s, sub string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

func TestCommitEditorShowsStagedAndKeepsDraft(t *testing.T) {
	a, dir := stagedApp(t)
	press(t, a, "c")
	mustContain(t, a, "subject 0/72")
	box := editorBox(t, a)
	for _, want := range []string{"main", "1 file +2 −0", "Staged ─", "b.txt", "+2 −0"} {
		if !strings.Contains(box, want) {
			t.Errorf("editor missing %q:\n%s", want, box)
		}
	}
	// The row carries the status letter and ends in its line counts.
	if row := lineWith(box, "b.txt"); !strings.Contains(row, "A ") || strings.Index(row, "+2") < strings.Index(row, "b.txt") {
		t.Errorf("staged row = %q", row)
	}
	typeText(t, a, "my draft")
	press(t, a, "esc")
	press(t, a, "c")
	if got := editorValue(t, a); got != "my draft" {
		t.Fatalf("draft = %q", got)
	}
	press(t, a, "esc")

	// Amend has its own text and leaves the draft alone.
	press(t, a, "A")
	if got := editorValue(t, a); got != "first" {
		t.Fatalf("amend = %q", got)
	}
	if box := editorBox(t, a); !strings.Contains(box, "main") || strings.Contains(box, "1 file") {
		t.Errorf("amend card should hold only the branch line:\n%s", box)
	}
	typeText(t, a, "x")
	press(t, a, "esc")
	press(t, a, "c")
	if got := editorValue(t, a); got != "my draft" {
		t.Fatalf("after amend: %q", got)
	}
	press(t, a, "ctrl+s")
	if got := strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s")); got != "my draft" {
		t.Fatalf("commit = %q (err %q)", got, a.err)
	}
	if err := writeFile(dir, "c.txt", "c\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "c.txt")
	press(t, a, "r", "c")
	if got := editorValue(t, a); got != "" {
		t.Errorf("after a commit the editor holds %q", got)
	}
}

func TestFailedCommitKeepsDraft(t *testing.T) {
	a, dir := stagedApp(t)
	gitIn(t, dir, "config", "core.hooksPath", ".git/hooks")
	writeHook(t, dir, "pre-commit", "#!/bin/sh\necho refused by hook >&2\nexit 1\n")
	press(t, a, "c")
	typeText(t, a, "keep me")
	press(t, a, "ctrl+s")
	if !strings.Contains(a.err, "refused by hook") {
		t.Fatalf("err = %q", a.err)
	}
	press(t, a, "c")
	if got := editorValue(t, a); got != "keep me" {
		t.Errorf("draft = %q", got)
	}
}

func TestAmendWarnsWhenPushed(t *testing.T) {
	a, dir, _ := tracked(t)
	press(t, a, "2", "A")
	mustContain(t, a, "already pushed; needs a force push")
	press(t, a, "esc")

	commitIn(t, dir, "local.txt", "local\n", "not pushed")
	press(t, a, "r", "A")
	if s := screen(a); strings.Contains(s, "already pushed") {
		t.Errorf("unpushed commit warned:\n%s", s)
	}
	press(t, a, "esc")

	// A gone upstream reports no counts, which is not "pushed".
	gitIn(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	press(t, a, "r", "A")
	if s := screen(a); a.modal == nil || strings.Contains(s, "already pushed") {
		t.Errorf("gone upstream warned (err %q):\n%s", a.err, s)
	}
}

func TestStagedRowsSanitizeAndCap(t *testing.T) {
	a, dir := stagedApp(t)
	if err := writeFile(dir, "x\x1b[2Jy.txt", "hi\n"); err != nil {
		t.Skipf("fs rejects name: %v", err)
	}
	gitIn(t, dir, "add", "--all")
	press(t, a, "r", "c")
	mustContain(t, a, "x?[2Jy.txt")
	if strings.Contains(a.View().Content, "\x1b[2J") {
		t.Error("escape sequence reached the screen")
	}
}

// Keys typed before the staged list arrives belong to the message.
func TestCommitEditorOpensAtOnce(t *testing.T) {
	a, _ := stagedApp(t)
	_, load := a.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if a.modal == nil || a.modal.editor == nil || a.busy != "" {
		t.Fatalf("no editor: busy=%q err=%q", a.busy, a.err)
	}
	_, quit := a.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if quit != nil {
		if _, ok := quit().(tea.QuitMsg); ok {
			t.Fatal("q quit the app")
		}
	}
	if got := editorValue(t, a); got != "q" {
		t.Errorf("value = %q", got)
	}
	// An answer for a closed editor is dropped by the next one.
	old := a.modal
	press(t, a, "esc", "c")
	a.Update(stagedMsg{into: old, files: []git.ChangedFile{{Path: "stale.txt"}}})
	if s := screen(a); strings.Contains(s, "stale.txt") {
		t.Errorf("stale list shown:\n%s", s)
	}
	drain(t, a, load)
}
