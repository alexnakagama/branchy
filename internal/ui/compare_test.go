package ui

import (
	"strings"
	"testing"

	"github.com/alexnakagama/branchy/internal/git"
)

// compareApp has main (the default base) and a topic branch with two files
// changed against it. HEAD stays on main.
func compareApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "topic")
	commitFile(t, dir, "b.txt", "bee\n", "add b")
	commitFile(t, dir, "c.txt", "sea\n", "add c")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "topic")
	return a, dir
}

func TestCompareShowsFilesAndDiff(t *testing.T) {
	a, _ := compareApp(t)
	press(t, a, "v")
	if a.view != viewCompare {
		t.Fatal("v must open the compare view")
	}
	mustContain(t, a, "Changed files", "topic", "vs main", "merge-base", "2 files", "+2 −0",
		"A  b.txt", "A  c.txt", "+1 −0", "+bee")
	press(t, a, "j")
	mustContain(t, a, "+sea")
	if strings.Contains(screen(a), "+bee") {
		t.Error("the first file's diff is still shown after j")
	}
}

func TestCompareToggleBaseAndBack(t *testing.T) {
	a, dir := compareApp(t)
	// HEAD is main, so both bases give the same files; the header tells them apart.
	press(t, a, "v")
	mustContain(t, a, "vs main")
	press(t, a, "t")
	mustContain(t, a, "vs HEAD", "b.txt")
	if strings.Contains(screen(a), "vs main") {
		t.Error("header still names the old base")
	}
	press(t, a, "t")
	mustContain(t, a, "vs main")

	// Selection survives; esc returns to Branches with topic still selected.
	press(t, a, "j", "esc")
	if a.view != viewBranches {
		t.Fatal("esc must return to Branches")
	}
	if b, _ := a.br.selected(); b.Name != "topic" {
		t.Errorf("selected %q after esc, want topic", b.Name)
	}
	mustContain(t, a, "Branches")
	_ = dir
}

func TestCompareBaseMovedOnShowsBehind(t *testing.T) {
	a, dir := compareApp(t)
	commitFile(t, dir, "m.txt", "m\n", "main moves")
	press(t, a, "r", "v")
	mustContain(t, a, "↑2", "↓1", "behind main by 1 commit")
	if strings.Contains(screen(a), "m.txt") {
		t.Error("a commit that landed on the base must not be listed")
	}
}

func TestCompareBaseItselfFallsBackToHead(t *testing.T) {
	a, _ := startApp(t)
	selectBranch(t, a, "main")
	press(t, a, "v")
	mustContain(t, a, "main vs HEAD", "this is the base", "No changes.")
	press(t, a, "t")
	mustContain(t, a, "no other base")
}

func TestCompareNoDefaultBase(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "branch", "-m", "trunk")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	press(t, a, "v")
	mustContain(t, a, "no default base", "vs HEAD")
}

func TestCompareDropsStaleAnswers(t *testing.T) {
	a, _ := compareApp(t)
	press(t, a, "v")
	old := a.cv.seq
	oldCmp := a.cv.cmp

	// An answer from before `t` (older seq, other base) must change nothing.
	press(t, a, "t")
	stale := compareMsg{seq: old, base: "refs/heads/main", target: "refs/heads/topic", cmp: git.Comparison{Base: "refs/heads/main", Target: "refs/heads/topic"}}
	a.Update(stale)
	if !a.cv.loaded || a.cv.cmp.Base != headRef {
		t.Errorf("stale answer replaced the comparison: %+v", a.cv.cmp)
	}
	// A matching seq with the wrong base is dropped too.
	a.Update(compareMsg{seq: a.cv.seq, base: "refs/heads/main", target: a.cv.target, cmp: oldCmp})
	if a.cv.cmp.Base != headRef {
		t.Errorf("wrong-base answer accepted: %+v", a.cv.cmp.Base)
	}

	// After esc a late answer must not reopen or fill the view.
	late := compareMsg{seq: a.cv.seq, base: a.cv.base, target: a.cv.target, cmp: oldCmp}
	press(t, a, "esc")
	a.Update(late)
	if a.view != viewBranches {
		t.Error("late answer changed the view")
	}
	press(t, a, "v")
	if !a.cv.loaded || a.cv.cmp.TipHash == "" {
		t.Error("reopening must load afresh")
	}
}

func TestCompareErrorShowsAndRecovers(t *testing.T) {
	a, dir := compareApp(t)
	gitIn(t, dir, "branch", "-q", "-D", "topic")
	press(t, a, "v")
	if a.err == "" || !a.cv.failed {
		t.Errorf("a deleted target must fail: err=%q failed=%v", a.err, a.cv.failed)
	}
	mustContain(t, a, "Comparison failed")
}

func TestCompareNoControlCharacters(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "topic")
	commitFile(t, dir, "ev\x1b[2Jil.txt", "x\x1b]0;pwned\x07y\n", "evil")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "topic")
	press(t, a, "v")
	out := a.View().Content
	if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]0;") || strings.Contains(out, "\x07") {
		t.Errorf("control sequence reached the screen: %q", out)
	}
}

func TestCompareRenderRows(t *testing.T) {
	var v compareView
	v.set(git.Comparison{
		Base: "refs/heads/main", Target: "refs/remotes/origin/x", MergeBase: strings.Repeat("a", 40), TotalFiles: 3, Added: 1, Deleted: 7,
		Files: []git.ChangedFile{
			{Status: "R", OldPath: "old.go", Path: "new.go", Added: 1, Deleted: 2},
			{Status: "A", Path: "img.png", Binary: true},
			{Status: "D", Path: "gone.go", Deleted: 5},
		}})
	v.list.setHeight(10)
	got := screenOf(v.render(60))
	for _, want := range []string{"origin/x vs main", "merge-base aaaaaaa", "3 files", "+1", "−7",
		"R  old.go → new.go", "+1 −2", "A  img.png", "bin", "D  gone.go", "+0 −5"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	var empty compareView
	empty.set(git.Comparison{Base: "refs/heads/main", Target: "refs/heads/x", MergeBase: strings.Repeat("a", 40)})
	if got := screenOf(empty.render(60)); !strings.Contains(got, "No changes.") {
		t.Errorf("empty = %q", got)
	}
}

func TestCompareDefBaseFollowsRefresh(t *testing.T) {
	a, _ := compareApp(t)
	press(t, a, "v")
	a.cv.defBase = "" // as if the base had not loaded when the view opened
	press(t, a, "r")
	if a.cv.defBase != "refs/heads/main" {
		t.Errorf("defBase = %q after refresh", a.cv.defBase)
	}
}
