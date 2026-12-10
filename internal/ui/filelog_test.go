package ui

import (
	"strings"
	"testing"
)

// historyApp has hist.txt, added and then renamed to new.txt and edited.
func historyApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	commitFile(t, dir, "hist.txt", "one\ntwo\nthree\n", "add hist")
	gitIn(t, dir, "mv", "hist.txt", "new.txt")
	gitIn(t, dir, "commit", "-q", "-m", "move")
	commitFile(t, dir, "new.txt", "one\ntwo\nthree\nfour\n", "grow")
	press(t, a, "r")
	return a, dir
}

func openHistory(t *testing.T, a *App, path string) {
	t.Helper()
	drain(t, a, a.startFileLog(path, viewStatus))
}

func TestFileLogShowsHistory(t *testing.T) {
	a, _ := historyApp(t)
	openHistory(t, a, "new.txt")
	mustContain(t, a, "history new.txt", "grow", "move", "add hist", "renamed", "+four")
	press(t, a, "G")
	mustContain(t, a, "+one")
	if strings.Contains(screen(a), "+four") {
		t.Error("the newest diff is still shown")
	}
	press(t, a, "esc")
	if a.view != viewStatus {
		t.Fatal("esc must return to where the history was opened from")
	}

	openHistory(t, a, "nope.txt")
	mustContain(t, a, "No commits touch nope.txt.")
}

func TestFileLogFromStatus(t *testing.T) {
	a, dir := historyApp(t)
	if err := writeFile(dir, "a.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(dir, "new.txt", "edited\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "j")
	e, ok := a.st.selected()
	if !ok || e.name() != "new.txt" {
		t.Fatalf("selected %q, want new.txt", e.name())
	}
	press(t, a, "L")
	mustContain(t, a, "history new.txt", "grow")
	press(t, a, "esc")
	if got, _ := a.st.selected(); a.view != viewStatus || got.name() != "new.txt" {
		t.Errorf("after esc: view %d, selected %q", a.view, got.name())
	}
}

func TestFileLogFromCompare(t *testing.T) {
	a, _ := compareApp(t)
	press(t, a, "v", "j", "L")
	if a.view != viewFileLog || a.fl.path != "c.txt" {
		t.Fatalf("view %d, path %q", a.view, a.fl.path)
	}
	// c.txt exists only on topic, and the history is HEAD's.
	mustContain(t, a, "No commits touch c.txt.")
	press(t, a, "esc")
	if f, _ := a.cv.selected(); a.view != viewCompare || f.Path != "c.txt" {
		t.Errorf("after esc: view %d, selected %q", a.view, f.Path)
	}
	mustContain(t, a, "+sea")

	// A commit made while the history is open shows on return.
	press(t, a, "L")
	gitIn(t, a.git.Dir, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	press(t, a, "r")
	before := a.cv.seq
	press(t, a, "esc")
	if a.cv.seq == before || a.cv.loading {
		t.Error("returning to Compare must reload it")
	}
}

func TestFileLogFromLog(t *testing.T) {
	a, dir := historyApp(t)
	// One file: no picker, and the commit is selected.
	press(t, a, "3", "g", "j")
	c, _ := a.lg.selected()
	if c.Subject != "move" {
		t.Fatalf("selected %q, want move", c.Subject)
	}
	press(t, a, "L")
	if a.view != viewFileLog || a.modal != nil || a.fl.path != "new.txt" {
		t.Fatalf("view %d, path %q", a.view, a.fl.path)
	}
	if got, _ := a.fl.selected(); got.Hash != c.Hash {
		t.Errorf("selected %q, want the commit L was pressed on", got.Subject)
	}
	press(t, a, "esc")
	if got, _ := a.lg.selected(); a.view != viewLog || got.Hash != c.Hash {
		t.Errorf("after esc: view %d, selected %q", a.view, got.Subject)
	}

	// Several files: pick one.
	if err := writeFile(dir, "x.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(dir, "y.txt", "y\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "x.txt", "y.txt")
	gitIn(t, dir, "commit", "-q", "-m", "two files")
	press(t, a, "r", "g", "L")
	if a.modal == nil {
		t.Fatal("a commit with two files must ask which")
	}
	mustContain(t, a, "x.txt", "y.txt")
	press(t, a, "j", "enter")
	if a.view != viewFileLog || a.fl.path != "y.txt" {
		t.Fatalf("view %d, path %q", a.view, a.fl.path)
	}
	press(t, a, "esc")

	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "nothing")
	press(t, a, "r", "g", "L")
	if a.view != viewLog {
		t.Fatal("a commit with no files must stay in Log")
	}
	mustContain(t, a, "commit changes no files")
}

func TestBlameShowsLines(t *testing.T) {
	a, dir := historyApp(t)
	openHistory(t, a, "new.txt")
	press(t, a, "B")
	if !a.fl.blame.on {
		t.Fatalf("B must switch to blame: %q", a.err)
	}
	head, _ := a.fl.selected()
	mustContain(t, a, "blame new.txt @ "+shortHash(head.Hash), "one", "four")
	mustMatch(t, a, `1 [0-9a-f]{7} +T +just now +│ one`)
	// The commit is named once for its run of lines.
	mustMatch(t, a, `2 +│ two`)
	press(t, a, "B")
	if a.fl.blame.on {
		t.Fatal("B must switch back")
	}
	mustContain(t, a, "history new.txt", "+four")

	commitFile(t, dir, "bin.dat", "a\x00b\n", "binary")
	openHistory(t, a, "bin.dat")
	press(t, a, "B")
	if a.fl.blame.on {
		t.Error("a binary file must not open blame")
	}
	mustContain(t, a, "binary file; no blame")
}

func TestBlameJump(t *testing.T) {
	a, _ := historyApp(t)
	openHistory(t, a, "new.txt")
	press(t, a, "B", "enter")
	if c, _ := a.fl.selected(); a.fl.blame.on || c.Subject != "add hist" {
		t.Fatalf("blame on %v, selected %q, want add hist", a.fl.blame.on, c.Subject)
	}
	mustContain(t, a, "+one")

	// esc leaves blame first, then the view.
	press(t, a, "B", "esc")
	if a.fl.blame.on || a.view != viewFileLog {
		t.Fatal("esc must return to the history")
	}
	press(t, a, "esc")
	if a.view != viewStatus {
		t.Fatal("a second esc must leave the view")
	}
}

func TestBlameParent(t *testing.T) {
	a, dir := historyApp(t)
	// A commit that renames the file and rewrites its second line.
	gitIn(t, dir, "mv", "new.txt", "last.txt")
	commitFile(t, dir, "last.txt", "one\nTWO\nthree\nfour\n", "shout")
	openHistory(t, a, "last.txt")
	press(t, a, "B", "j", ",")
	parent := gitIn(t, dir, "rev-parse", "HEAD^")
	if b := a.fl.blame; b.path != "new.txt" || b.rev != strings.TrimSpace(parent) {
		t.Fatalf("blaming %q @ %q (%q), want new.txt at the parent", b.path, b.rev, a.err)
	}
	if l, _ := a.fl.blame.selected(); l.Text != "two" {
		t.Errorf("cursor on %q, want two", l.Text)
	}
	mustContain(t, a, "blame new.txt @ "+shortHash(a.fl.blame.rev))

	// "two" came with the commit that added the file, which has no parent version.
	before := a.fl.blame.rev
	press(t, a, ",")
	mustContain(t, a, "no older version")
	if a.fl.blame.rev != before {
		t.Error("a refused , must keep the blame on screen")
	}

	// The root commit is a boundary.
	openHistory(t, a, "a.txt")
	press(t, a, "B", ",")
	mustContain(t, a, "no older version")
}

func TestBlameLandsLate(t *testing.T) {
	a, _ := historyApp(t)

	// Leaving the view takes the loading message with it.
	openHistory(t, a, "new.txt")
	_, load := a.Update(keyMsg("B"))
	press(t, a, "esc")
	drain(t, a, load)
	if a.info != "" {
		t.Errorf("info %q left behind", a.info)
	}

	// A filter being typed is not interrupted.
	openHistory(t, a, "new.txt")
	_, load = a.Update(keyMsg("B"))
	press(t, a, "/")
	drain(t, a, load)
	if a.fl.blame.on || !a.fl.list.filtering || a.info != "" {
		t.Errorf("blame on %v, filtering %v, info %q", a.fl.blame.on, a.fl.list.filtering, a.info)
	}
}
