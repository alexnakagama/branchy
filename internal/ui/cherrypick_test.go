package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestPickRefusal(t *testing.T) {
	other := git.Branch{Name: "feature", Ref: "refs/heads/feature"}
	current := git.Branch{Name: "main", Ref: "refs/heads/main", Current: true}
	clean := git.Status{Branch: "main"}
	cases := []struct {
		name string
		b    git.Branch
		st   git.Status
		op   git.Operation
		want string // substring; "" means allowed
	}{
		{"ok", other, clean, git.OpNone, ""},
		{"untracked only", other, git.Status{Files: []git.FileChange{untracked}}, git.OpNone, ""},
		{"current branch", current, clean, git.OpNone, "onto itself"},
		{"merge in progress", other, clean, git.OpMerge, "already in progress"},
		{"cherry-pick in progress", other, clean, git.OpCherryPick, "C to continue, S to skip, X to abort"},
		{"detached", other, git.Status{Detached: true}, git.OpNone, "detached"},
		{"unborn", other, git.Status{Initial: true}, git.OpNone, "cherry-pick needs at least one commit"},
		{"modified", other, git.Status{Files: []git.FileChange{modified}}, git.OpNone, "commit or stash"},
		{"staged", other, git.Status{Files: []git.FileChange{staged}}, git.OpNone, "commit or stash"},
	}
	for _, c := range cases {
		got := pickRefusal(c.b, c.st, c.op)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPickTitleAndConfirmText(t *testing.T) {
	cs := make([]git.Commit, 8)
	for i := range cs {
		cs[i] = git.Commit{Short: "abc123" + string(rune('a'+i)), Subject: "subject " + string(rune('a'+i))}
	}
	if got := pickTitle("feature", "main", git.CherryScan{Commits: cs, Total: 8}); got != "Cherry-pick from feature onto main" {
		t.Errorf("title = %q", got)
	}
	if got := pickTitle("feature", "main", git.CherryScan{Commits: cs, Total: 450}); !strings.HasSuffix(got, "(newest 8 of 450)") {
		t.Errorf("capped title = %q", got)
	}
	text := ansi.Strip(pickConfirmText("fe\x1b[2Jature", "ma‮in", cs).render(80, 11))
	for _, w := range []string{"Cherry-pick 8 commits from", "subject a", "… 2 more", "X undoes the whole pick"} {
		if !strings.Contains(text, w) {
			t.Errorf("confirm text missing %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "subject h") || strings.ContainsAny(text, "\x1b‮") {
		t.Errorf("long list or unsanitized names:\n%s", text)
	}
	if got := ansi.Strip(pickConfirmText("f", "m", cs[:1]).render(80, 11)); !strings.Contains(got, "Cherry-pick 1 commit from") {
		t.Errorf("singular: %q", got)
	}
}

func TestClip(t *testing.T) {
	if clip("short", 10) != "short" || clip("abcdef", 4) != "abc…" || clip("日本語日本語", 3) != "日本…" {
		t.Error("clip")
	}
}
