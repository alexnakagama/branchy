package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestTagsViewLists(t *testing.T) {
	a, dir := startApp(t)
	mustEmpty := func() {
		t.Helper()
		press(t, a, "7")
		if a.view != viewTags {
			t.Fatalf("view = %d, want tags", a.view)
		}
		mustContain(t, a, "No tags.")
	}
	mustEmpty()
	gitIn(t, dir, "tag", "light")
	gitIn(t, dir, "tag", "-a", "-m", "release one", "v1")
	press(t, a, "r")
	mustContain(t, a, "light", "v1")
	wide := screenOf(a.tg.render(100)) // the side-by-side pane drops the extra columns
	for _, want := range []string{chip("annotated"), "release one"} {
		if !strings.Contains(wide, want) {
			t.Errorf("wide list missing %q:\n%s", want, wide)
		}
	}
	if tg, ok := a.tg.selected(); !ok || tg.Name == "" {
		t.Errorf("selected = %+v, %v", tg, ok)
	}
	press(t, a, "1")
	if a.view != viewBranches {
		t.Errorf("view = %d", a.view)
	}
}

func TestTagDetail(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "tag", "-a", "-m", "release one\n\nthe body", "v1")
	gitIn(t, dir, "tag", "light")
	press(t, a, "7", "r")
	selectTag := func(name string) {
		t.Helper()
		for _, k := range []string{"j", "k"} {
			for range 3 {
				if tg, _ := a.tg.selected(); tg.Name == name {
					return
				}
				press(t, a, k)
			}
		}
		t.Fatalf("tag %q not selectable", name)
	}
	selectTag("v1")
	tg, _ := a.tg.selected()
	key, title, _ := a.tagDetail()
	if key != "tag:v1@"+tg.Object || title != "tag v1" {
		t.Errorf("key %q title %q", key, title)
	}
	mustContain(t, a, chip("v1"), "target", "release one", "the body", "Commits · 1")
	selectTag("light")
	if k, _, _ := a.tagDetail(); !strings.HasPrefix(k, "tag:light@") {
		t.Errorf("key %q", k)
	}
	mustContain(t, a, chip("light"), "target", "Commits · 1")
}

func tagNames(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Fields(gitIn(t, dir, "tag", "--list"))
}

func TestTagCreate(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "7", "n")
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("n must open the name prompt")
	}
	press(t, a, "enter") // empty name
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("an empty name must not be accepted")
	}
	press(t, a, "v", "1", "enter")
	if a.modal == nil || a.modal.editor == nil {
		t.Fatal("the name must lead to the message editor")
	}
	press(t, a, "r", "e", "l", "ctrl+s")
	if got := tagNames(t, dir); len(got) != 1 || got[0] != "v1" {
		t.Fatalf("tags = %v", got)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "tag", "--list", "--format=%(contents)", "v1")); got != "rel" {
		t.Errorf("message = %q", got)
	}
	mustContain(t, a, "v1")

	// esc in the editor creates nothing
	press(t, a, "n", "v", "2", "enter", "esc")
	if a.modal != nil || len(tagNames(t, dir)) != 1 {
		t.Errorf("esc must cancel; tags = %v", tagNames(t, dir))
	}
	// an existing name is refused by git and reported
	press(t, a, "n", "v", "1", "enter", "x", "ctrl+s")
	if a.err == "" || len(tagNames(t, dir)) != 1 {
		t.Errorf("duplicate: err=%q tags=%v", a.err, tagNames(t, dir))
	}
}

func TestTagDelete(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "tag", "keep")
	press(t, a, "7", "r", "d")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("d must open a destructive confirm")
	}
	press(t, a, "enter") // defaults to Cancel
	if len(tagNames(t, dir)) != 1 {
		t.Fatal("enter on the default focus must not delete")
	}
	press(t, a, "d", "y")
	if len(tagNames(t, dir)) != 0 {
		t.Error("confirmed delete must remove the tag")
	}
	mustContain(t, a, "No tags.")
}

func TestTagDeleteEverywhereAndPush(t *testing.T) {
	a, dir := startApp(t)
	bare := bareRemote(t, dir, "origin")
	gitIn(t, dir, "tag", "v1")
	press(t, a, "r", "7", "P")
	if got := strings.Fields(gitIn(t, bare, "tag", "--list")); len(got) != 1 || got[0] != "v1" {
		t.Fatalf("remote tags after P = %v (err %q)", got, a.err)
	}
	press(t, a, "D")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("D must open a destructive confirm")
	}
	press(t, a, "y")
	if len(tagNames(t, dir)) != 0 || strings.TrimSpace(gitIn(t, bare, "tag", "--list")) != "" {
		t.Errorf("local %v, remote %q", tagNames(t, dir), gitIn(t, bare, "tag", "--list"))
	}
}

func TestTagRemoteChoice(t *testing.T) {
	a, dir := startApp(t)
	press(t, a, "7", "P") // no tags: nothing happens
	a.tg.set(nil)
	gitIn(t, dir, "tag", "v1")
	press(t, a, "r", "P")
	if a.err == "" {
		t.Error("no remote must be reported")
	}
	b1, b2 := bareRemote(t, dir, "origin"), bareRemote(t, dir, "backup")
	press(t, a, "r", "P")
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("several remotes must ask which")
	}
	press(t, a, "x", "enter")
	if a.modal == nil {
		t.Fatal("an unknown remote must not be accepted")
	}
	press(t, a, "backspace", "b", "a", "c", "k", "u", "p", "enter")
	if strings.TrimSpace(gitIn(t, b2, "tag", "--list")) != "v1" || strings.TrimSpace(gitIn(t, b1, "tag", "--list")) != "" {
		t.Errorf("tag must reach only backup; err=%q", a.err)
	}
}

func TestTagFromLog(t *testing.T) {
	a, dir := startApp(t)
	head := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	press(t, a, "3", "t")
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("t in Log must open the name prompt")
	}
	press(t, a, "l", "o", "g", "enter", "m", "ctrl+s")
	if got := strings.TrimSpace(gitIn(t, dir, "rev-parse", "log^{commit}")); got != head {
		t.Errorf("tag at %s, want the selected commit %s", got, head)
	}
}

func TestTagFromBranch(t *testing.T) {
	a, dir := startApp(t)
	selectBranch(t, a, "feature")
	want := strings.TrimSpace(gitIn(t, dir, "rev-parse", "feature"))
	press(t, a, "t", "b", "r", "enter", "m", "ctrl+s")
	if got := strings.TrimSpace(gitIn(t, dir, "rev-parse", "br^{commit}")); got != want {
		t.Errorf("tag at %s, want the branch tip %s", got, want)
	}
}

func TestJumpToCommitInScope(t *testing.T) {
	a, dir := startApp(t)
	first := strings.TrimSpace(gitIn(t, dir, "rev-list", "--max-parents=0", "HEAD"))
	gitIn(t, dir, "tag", "root", first)
	press(t, a, "7", "r")
	press(t, a, "enter")
	if a.view != viewLog {
		t.Fatalf("view = %d, want Log", a.view)
	}
	if got := a.lg.list.selectedID(); got != first {
		t.Errorf("selected %q, want %q", got, first)
	}
}

// A tag on a commit outside HEAD's history reloads the Log with all history and
// selects it once that lands.
func TestJumpToCommitOutsideScope(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "side")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "only on side")
	side := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	gitIn(t, dir, "tag", "sidetag")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r", "7")
	if a.lg.list.selectID(side) {
		t.Skip("the commit is already in scope")
	}
	press(t, a, "enter")
	if a.view != viewLog || !a.lg.all {
		t.Fatalf("view=%d all=%v", a.view, a.lg.all)
	}
	if got := a.lg.list.selectedID(); got != side || a.lg.pending != "" {
		t.Errorf("selected %q pending %q, want %q", got, a.lg.pending, side)
	}
}

func TestTagEnterNotACommit(t *testing.T) {
	a, dir := startApp(t)
	tree := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD^{tree}"))
	gitIn(t, dir, "tag", "treetag", tree)
	press(t, a, "7", "r", "enter")
	if a.view != viewTags || a.err == "" {
		t.Errorf("view=%d err=%q", a.view, a.err)
	}
}

func TestSelectIDClearsFilter(t *testing.T) {
	var l listModel
	l.set([]string{"a", "b"}, []string{"apple", "banana"})
	l.setHeight(5)
	l.setFilter("ban")
	if !l.selectID("a") || l.filter != "" || l.selectedID() != "a" {
		t.Errorf("filter %q selected %q", l.filter, l.selectedID())
	}
	if l.selectID("zzz") {
		t.Error("unknown id must not be found")
	}
}

func TestBranchDetailLatestTag(t *testing.T) {
	a, dir := startApp(t)
	selectBranch(t, a, "main")
	mustContain(t, a, "latest")
	if strings.Contains(screen(a), "latest tag") {
		t.Error("no tag: the row must be hidden")
	}
	before, _, _ := a.branchDetail()
	gitIn(t, dir, "tag", "v1.0")
	press(t, a, "r")
	if after, _, _ := a.branchDetail(); after == before {
		t.Error("the detail cache key must change when the tags do")
	}
	mustContain(t, a, "latest tag", "v1.0")
}

func TestTagBadgeWholeOrAbsent(t *testing.T) {
	var v tagsView
	v.list.setHeight(5)
	v.set([]git.Tag{{Name: "release-2024.01", Ref: "refs/tags/release-2024.01", Short: "abc1234", Subject: "a subject line", Annotated: true, Date: time.Now()}})
	for w := 30; w <= 90; w++ {
		got := screenOf(v.render(w))
		if strings.Contains(got, "annot") && !strings.Contains(got, "annotated"+icons.pillRight) {
			t.Errorf("width %d: cut badge: %q", w, got)
		}
		if w >= 60 && !strings.Contains(got, "release-2024.01") {
			t.Errorf("width %d: name cut: %q", w, got)
		}
	}
}
