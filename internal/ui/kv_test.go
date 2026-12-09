package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestKVBlock(t *testing.T) {
	rows := []kvRow{
		kv("a", "one"),
		kv("committer", strings.Repeat("long ", 30)),
		{key: "path", val: []piece{{text: "/" + strings.Repeat("deep/", 30) + "end"}}, path: true},
		kv("evil", "x\x1b[2J\u202Ey\nz"),
	}
	got := stripped(kvBlock(rows, 60))
	if len(got) != len(rows) {
		t.Fatalf("%d rows", len(got))
	}
	if got[0] != "a          one" || !strings.HasPrefix(got[1], "committer  long") {
		t.Errorf("alignment: %q %q", got[0], got[1])
	}
	for _, l := range got {
		if ansi.StringWidth(l) > 60 {
			t.Errorf("too wide: %q", l)
		}
	}
	if !strings.HasSuffix(got[1], "…") || !strings.HasSuffix(got[2], "deep/end") {
		t.Errorf("truncation: %q %q", got[1], got[2])
	}
	if got[3] != "evil       x?[2J?y?z" {
		t.Errorf("unsanitized: %q", got[3])
	}
}

func TestRefLabels(t *testing.T) {
	var got []string
	for _, p := range refLabels([]string{"HEAD -> refs/heads/main", "tag: refs/tags/v1", "refs/remotes/origin/main", "refs/heads/x", "refs/stash"}) {
		got = append(got, p.text)
	}
	if want := "HEAD → main · tag v1 · origin/main · x · refs/stash"; strings.Join(got, " ") != want {
		t.Errorf("got %q", strings.Join(got, " "))
	}
}

func TestCommitHeadSanitizesAndKeepsMessagePlain(t *testing.T) {
	when := time.Unix(1700000000, 0)
	head := commitHead(git.CommitInfo{
		Hash: strings.Repeat("a", 40), Parents: []string{strings.Repeat("b", 40), strings.Repeat("c", 40)},
		Author: "Ev\x1b]0;x\x07il", AuthorEmail: "e@x", Committer: "Other", CommitterEmail: "o@x",
		AuthorDate: when, CommitDate: when.Add(time.Hour),
		Message: "subject\x1b[2J\n\n- a bullet, not a removed line", Notes: "n\u202Eote",
	})
	rows := head(80)
	all := strings.Join(stripped(rows), "\n")
	if strings.ContainsAny(all, "\x1b\x07\u202E") || strings.Contains(strings.Join(rows, ""), "\x1b[2J") {
		t.Errorf("unsanitized:\n%q", all)
	}
	for _, want := range []string{"merge", "bbbbbbb ccccccc", "committer  Other <o@x>", "committed", "- a bullet", "Notes:"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q:\n%s", want, all)
		}
	}
	for _, r := range rows {
		if strings.Contains(r, "bullet") && r != "    - a bullet, not a removed line" {
			t.Errorf("the message is colored: %q", r)
		}
	}
}

// Log, Reflog and Rebase share the commit header.
func TestCommitDetailHeader(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "topic")
	if err := writeFile(dir, "b.txt", "b\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "b.txt")
	gitIn(t, dir, "commit", "-q", "-m", "add b")
	gitIn(t, dir, "tag", "v9")
	short := strings.TrimSpace(gitIn(t, dir, "rev-parse", "--short", "HEAD"))
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	press(t, a, "r", "3", "g")
	for _, view := range []string{"log", "reflog", "rebase"} {
		switch view {
		case "reflog":
			press(t, a, "5", "g")
		case "rebase":
			press(t, a, "1")
			selectBranch(t, a, "topic")
			press(t, a, "i")
			if a.view != viewRebase {
				t.Fatalf("no rebase view: %q", a.err)
			}
		}
		mustContain(t, a, short, "HEAD → topic", "tag v9", "T <t@example.com>", "add b", "b.txt")
		mustMatch(t, a, `author\s+T <`)
	}
	// The patch of the log view, under the header.
	press(t, a, "esc", "3", "g", "enter")
	mustContain(t, a, "A  b.txt  +1 −0", "+b")
}

func TestBranchDetailFitsSmallestTerminal(t *testing.T) {
	a, _ := startApp(t)
	b := git.Branch{Ref: "refs/heads/x", Name: strings.Repeat("very-long-name-", 8), Hash: "abc1234",
		Upstream: "origin/" + strings.Repeat("long-", 20), Ahead: 12, Behind: 3,
		Subject: strings.Repeat("subject ", 20), Date: time.Unix(1700000000, 0)}
	_, cmd := a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	drain(t, a, cmd)
	for _, r := range branchHead(b, "main", true, nil, "")(a.dt.vp.Width()) {
		if ansi.StringWidth(r) > a.dt.vp.Width() {
			t.Errorf("too wide: %q", ansi.Strip(r))
		}
	}
	lines := strings.Split(screen(a), "\n")
	if len(lines) != minHeight {
		t.Errorf("%d lines, want %d:\n%s", len(lines), minHeight, screen(a))
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > minWidth {
			t.Errorf("too wide: %q", l)
		}
	}
	mustContain(t, a, "branch", "latest", "Recent commits")
}

func TestTrackBar(t *testing.T) {
	if got := trackBar(0, 0, 6); got != "" {
		t.Errorf("both zero = %q", got)
	}
	if got := ansi.Strip(trackBar(4, 2, 6)); got != "██████ 4 ahead · 2 behind" {
		t.Errorf("bar = %q", got)
	}
	if got := ansi.Strip(trackBar(1, 0, 6)); got != "█░░░░░ 1 ahead" {
		t.Errorf("bar = %q", got)
	}
	if got := ansi.Strip(trackBar(100, 1, 6)); !strings.HasPrefix(got, "██████ ") {
		t.Errorf("scaled bar = %q", got)
	}
	was := monochrome
	monochrome = true
	defer func() { monochrome = was }()
	if got := trackBar(4, 2, 6); got != "4 ahead · 2 behind" {
		t.Errorf("monochrome = %q", got)
	}
}

func TestBranchHeadCard(t *testing.T) {
	b := git.Branch{Ref: "refs/heads/x", Name: "x", Hash: "abc1234", Upstream: "origin/x", Ahead: 4, Behind: 2,
		Subject: "do it", Date: time.Unix(1700000000, 0), Current: true}
	stat := &git.Comparison{Added: 10, Deleted: 3, TotalFiles: 2}
	var rows []string
	for _, r := range branchHead(b, "main", false, stat, "")(60) {
		rows = append(rows, ansi.Strip(r))
	}
	all := strings.Join(rows, "\n")
	for _, want := range []string{"x", "abc1234", "4 ahead · 2 behind", "+10 −3 across 2 files", "base"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	if strings.Index(all, "origin/x") > strings.Index(all, "4 ahead") {
		t.Errorf("bar above upstream:\n%s", all)
	}
	for _, r := range branchHead(b, "main", false, nil, "")(60) {
		if strings.Contains(ansi.Strip(r), "changed") {
			t.Errorf("stat row without stat: %q", r)
		}
	}
}

func TestBranchCommits(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	commits := []git.Commit{
		{Short: "aaa1111", Subject: "first thing", Author: "Ann Lee", Date: now.Add(-time.Hour)},
		{Short: "bbb2222", Subject: "second\x1b[31m thing " + strings.Repeat("long ", 30), Author: "Bob", Date: now.Add(-2 * time.Hour)},
		{Short: "ccc3333", Subject: "old", Author: "Cy", Date: now.Add(-72 * time.Hour)},
	}
	for _, w := range []int{20, 30, 60} {
		rows := branchCommits("Recent commits", commits, now, w)
		for _, r := range rows {
			if ansi.StringWidth(r) > w {
				t.Errorf("w=%d too wide: %q", w, ansi.Strip(r))
			}
			if strings.Contains(ansi.Strip(r), "\x1b") {
				t.Errorf("escape leaked: %q", r)
			}
		}
	}
	rows := branchCommits("Recent commits", commits, now, 60)
	var got []string
	for _, r := range rows {
		got = append(got, ansi.Strip(r))
	}
	all := strings.Join(got, "\n")
	if strings.Count(all, "Today") != 1 {
		t.Errorf("want one Today separator:\n%s", all)
	}
	for _, want := range []string{"Recent commits", "● aaa1111 first thing", "Ann", "Bob", "● ccc3333"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	if len(got) != 6 {
		t.Errorf("%d rows, want 6 (rule, 2 days, 3 commits):\n%s", len(got), all)
	}
}
