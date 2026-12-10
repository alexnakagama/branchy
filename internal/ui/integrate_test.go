package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

var (
	modified   = git.FileChange{Path: "m.txt", X: '.', Y: 'M'}
	staged     = git.FileChange{Path: "s.txt", X: 'M', Y: '.'}
	untracked  = git.FileChange{Path: "u.txt", X: '?', Y: '?'}
	conflicted = git.FileChange{Path: "c.txt", X: 'U', Y: 'U', Conflict: true}
)

func TestIntegrateRefusal(t *testing.T) {
	clean := git.Status{Branch: "main"}
	cases := []struct {
		name string
		st   git.Status
		op   git.Operation
		want string // substring; "" means allowed
	}{
		{"clean", clean, git.OpNone, ""},
		{"untracked only", git.Status{Branch: "main", Files: []git.FileChange{untracked}}, git.OpNone, ""},
		{"merge in progress", clean, git.OpMerge, "a merge is already in progress: C to continue, X to abort"},
		{"rebase in progress", clean, git.OpRebase, "a rebase is already in progress: C to continue"},
		{"cherry-pick in progress", clean, git.OpCherryPick, "a cherry-pick is already in progress: C to continue, S to skip, X to abort"},
		{"am in progress", clean, git.OpAm, "an am session is already in progress"},
		{"detached", git.Status{Detached: true}, git.OpNone, "HEAD is detached: switch to a branch first"},
		{"unborn", git.Status{Branch: "main", Initial: true}, git.OpNone, "merge needs at least one commit"},
		{"modified", git.Status{Branch: "main", Files: []git.FileChange{untracked, modified}}, git.OpNone, "commit or stash your changes first"},
		{"staged", git.Status{Branch: "main", Files: []git.FileChange{staged}}, git.OpNone, "commit or stash your changes first"},
		{"conflicted", git.Status{Branch: "main", Files: []git.FileChange{conflicted}, HasConflict: true}, git.OpNone, "commit or stash"},
		// Order: an operation in progress wins over everything else.
		{"op before dirty", git.Status{Detached: true, Files: []git.FileChange{modified}}, git.OpRebase, "already in progress"},
		{"detached before dirty", git.Status{Detached: true, Files: []git.FileChange{modified}}, git.OpNone, "detached"},
	}
	for _, c := range cases {
		got := integrateRefusal(kindMerge, c.st, c.op)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := integrateRefusal(kindRebase, git.Status{Initial: true}, git.OpNone); got != "rebase needs at least one commit" {
		t.Errorf("unborn rebase: %q", got)
	}
}

func TestPreviewText(t *testing.T) {
	cases := []struct {
		name        string
		kind        string
		in          git.Integration
		want        []string
		notWant     []string
		destructive bool
	}{
		{"merge ff", kindMerge, git.Integration{Incoming: 3},
			[]string{"Merge feature into main?\n", "3 commits incoming; can fast-forward (no merge commit)."}, nil, false},
		{"merge one", kindMerge, git.Integration{Incoming: 1},
			[]string{"1 commit incoming;"}, nil, false},
		{"merge commit", kindMerge, git.Integration{Incoming: 3, Outgoing: 2, Pushed: 2},
			[]string{"3 commits incoming; main has 2 commits of its own, so a merge commit is created."}, []string{"force"}, false},
		{"merge commit one own", kindMerge, git.Integration{Incoming: 1, Outgoing: 1},
			[]string{"main has 1 commit of its own"}, nil, false},
		{"rebase", kindRebase, git.Integration{Incoming: 3, Outgoing: 2, Replayed: 2},
			[]string{"Rebase main onto feature?\n", "Replays 2 commits of main on top of 3 new ones."}, []string{"force", "dropped"}, true},
		{"rebase singular", kindRebase, git.Integration{Incoming: 1, Outgoing: 1, Replayed: 1},
			[]string{"Replays 1 commit of main on top of 1 new one."}, nil, true},
		{"rebase one pushed", kindRebase, git.Integration{Incoming: 3, Outgoing: 2, Replayed: 2, Pushed: 1},
			[]string{"\n1 commit of main is already pushed: you will need a force push (F)."}, nil, true},
		{"rebase all pushed", kindRebase, git.Integration{Incoming: 3, Outgoing: 2, Replayed: 2, Pushed: 2},
			[]string{"2 commits of main are already pushed: you will need a force push (F)."}, nil, true},
		{"rebase drops some", kindRebase, git.Integration{Incoming: 1, Outgoing: 4, Replayed: 2},
			[]string{"Replays 2 commits of main", "\n2 commits (merges, or changes feature already has) are dropped."}, nil, true},
		{"rebase replays none", kindRebase, git.Integration{Incoming: 2, Outgoing: 1},
			[]string{"Moves main to feature (2 new ones), replaying none of its commits.", "1 commit (merges, or changes feature already has) is dropped."}, []string{"Replays"}, true},
		{"rebase ff", kindRebase, git.Integration{Incoming: 3},
			[]string{"Rebase main onto feature?\n", "3 commits incoming; fast-forward, nothing is rewritten."}, []string{"Replays"}, false},
	}
	for _, c := range cases {
		body, risk := previewText(c.kind, "main", "feature", c.in)
		text, destructive := plainBody(body), risk == components.KindDanger
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: %q missing %q", c.name, text, w)
			}
		}
		for _, w := range c.notWant {
			if strings.Contains(text, w) {
				t.Errorf("%s: %q must not contain %q", c.name, text, w)
			}
		}
		if destructive != c.destructive {
			t.Errorf("%s: destructive = %v", c.name, destructive)
		}
	}

	// Names are sanitized.
	body, _ := previewText(kindMerge, "ma\x1b[2Jin", "fe\u202eature", git.Integration{Incoming: 1})
	text := plainBody(body)
	if strings.ContainsAny(text, "\x1b‮") {
		t.Errorf("unsanitized name in %q", text)
	}
}

func TestContinueRefusalAndSkipRefusal(t *testing.T) {
	cases := []struct {
		name string
		st   git.Status
		op   git.Operation
		want string
	}{
		{"nothing", git.Status{}, git.OpNone, "nothing to continue"},
		{"cherry-pick ready", git.Status{}, git.OpCherryPick, ""},
		{"cherry-pick conflict", git.Status{HasConflict: true, Files: []git.FileChange{conflicted}}, git.OpCherryPick,
			"1 conflicted file left: resolve it and stage it with space in Status"},
		{"revert ready", git.Status{}, git.OpRevert, ""},
		{"revert conflict", git.Status{HasConflict: true, Files: []git.FileChange{conflicted}}, git.OpRevert,
			"1 conflicted file left: resolve it and stage it with space in Status"},
		{"am", git.Status{}, git.OpAm, "finish the am outside branchy, or X to abort"},
		{"merge conflicts", git.Status{HasConflict: true, Files: []git.FileChange{conflicted, conflicted, modified}}, git.OpMerge,
			"2 conflicted files left: resolve them and stage with space in Status"},
		{"rebase one conflict", git.Status{HasConflict: true, Files: []git.FileChange{conflicted}}, git.OpRebase,
			"1 conflicted file left: resolve it and stage it with space in Status"},
		{"rebase unstaged", git.Status{Files: []git.FileChange{staged, modified}}, git.OpRebase, "stage or discard unstaged changes first"},
		{"rebase ready", git.Status{Files: []git.FileChange{staged, untracked}}, git.OpRebase, ""},
		{"merge unstaged is fine", git.Status{Files: []git.FileChange{modified}}, git.OpMerge, ""},
		{"merge ready", git.Status{}, git.OpMerge, ""},
	}
	for _, c := range cases {
		if got := continueRefusal(c.st, c.op); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}

	for _, op := range []git.Operation{git.OpNone, git.OpMerge, git.OpAm} {
		if skipRefusal(op) == "" {
			t.Errorf("skip during %q: want a refusal", op)
		}
	}
	for _, op := range []git.Operation{git.OpRebase, git.OpCherryPick, git.OpRevert} {
		if r := skipRefusal(op); r != "" {
			t.Errorf("skip during a %s: %q", op, r)
		}
	}
}

func TestBannerAndHints(t *testing.T) {
	conflict := git.Status{HasConflict: true, Files: []git.FileChange{conflicted}}
	cases := []struct {
		name string
		st   git.Status
		op   git.Operation
		want []string
	}{
		{"merge conflicts", conflict, git.OpMerge, []string{"MERGE IN PROGRESS", "1 conflicted, O/T/e/space", "X to abort"}},
		{"merge ready", git.Status{}, git.OpMerge, []string{"MERGE READY", "no conflicts left, C to continue", "X to abort"}},
		{"rebase conflicts", conflict, git.OpRebase, []string{"REBASE IN PROGRESS", "1 conflicted, O/T/e/space", "S skip", "X abort"}},
		{"rebase ready", git.Status{}, git.OpRebase, []string{"REBASE READY", "no conflicts left, C to continue", "S to skip"}},
		{"cherry-pick conflicts", conflict, git.OpCherryPick, []string{"CHERRY-PICK IN PROGRESS", "1 conflicted, O/T/e/space", "S skip", "X undo all picks"}},
		{"cherry-pick ready", git.Status{}, git.OpCherryPick, []string{"CHERRY-PICK READY", "C to continue", "S to skip", "X to undo all picks"}},
		{"revert conflicts", conflict, git.OpRevert, []string{"REVERT IN PROGRESS", "1 conflicted, O/T/e/space", "S skip", "X abort"}},
		{"revert ready", git.Status{}, git.OpRevert, []string{"REVERT READY", "C to continue", "S to skip"}},
		{"stray conflict", conflict, git.OpNone, []string{"CONFLICTS: 1 conflicted, O/T/e/space"}},
	}
	for _, c := range cases {
		got := bannerFor(c.st, c.op)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q missing %q", c.name, got, w)
			}
		}
	}
	if got := bannerFor(git.Status{}, git.OpNone); got != "" {
		t.Errorf("clean: %q", got)
	}
	if strings.Contains(bannerFor(conflict, git.OpMerge), "S ") {
		t.Error("the merge banner must not offer skip")
	}

	if !strings.Contains(drawn(opHints(git.OpCherryPick)), "S skip") {
		t.Error("the cherry-pick footer must offer skip")
	}
	if h := drawn(opHints(git.OpRevert)); !strings.Contains(h, "C continue") || !strings.Contains(h, "S skip") {
		t.Errorf("the revert footer must offer continue and skip: %q", h)
	}
	if opHints(git.OpNone) != nil || !strings.Contains(drawn(opHints(git.OpRebase)), "S skip") ||
		strings.Contains(drawn(opHints(git.OpMerge)), "S skip") || !strings.Contains(drawn(opHints(git.OpMerge)), "C continue") {
		t.Error("footer hints do not match the operation")
	}
}

func TestSideText(t *testing.T) {
	cases := []struct {
		op           git.Operation
		ours, theirs string
	}{
		{git.OpMerge, "the version on HEAD", "incoming version being merged"},
		{git.OpCherryPick, "the version on HEAD", "commit being picked"},
		{git.OpRebase, "new base, with the commits replayed so far", "your commit being replayed"},
		{git.OpNone, "before the apply", "the stash"},
		{git.OpRevert, "the version on HEAD", "result of the revert"},
		{git.OpAm, "the version on HEAD", "patch being applied"},
	}
	for _, c := range cases {
		if got := sideText(c.op, git.SideOurs); !strings.Contains(got, c.ours) || !strings.Contains(got, `"ours"`) {
			t.Errorf("%q ours: %q", c.op, got)
		}
		if got := sideText(c.op, git.SideTheirs); !strings.Contains(got, c.theirs) || !strings.Contains(got, `"theirs"`) {
			t.Errorf("%q theirs: %q", c.op, got)
		}
	}
}

func TestTakeText(t *testing.T) {
	// Which of ours/theirs deletes the file, per unmerged kind.
	missing := map[string][2]bool{
		"DD": {true, true}, "AU": {false, true}, "UD": {false, true},
		"UA": {true, false}, "DU": {true, false}, "AA": {false, false}, "UU": {false, false},
	}
	for xy, want := range missing {
		f := git.FileChange{Path: "c.txt", X: xy[0], Y: xy[1], Conflict: true}
		for i, s := range []git.Side{git.SideOurs, git.SideTheirs} {
			text := takeText(git.OpMerge, f, s)
			if got := strings.HasPrefix(text, "DELETE c.txt?"); got != want[i] {
				t.Errorf("%s side %d: %q", xy, s, text)
			}
		}
	}
	f := git.FileChange{Path: "c\x1b.txt", X: 'U', Y: 'U', Conflict: true}
	if got := takeText(git.OpRebase, f, git.SideOurs); !strings.Contains(got, "continuing drops it") || strings.ContainsRune(got, 0x1b) {
		t.Errorf("rebase ours: %q", got)
	}
}

func TestHelpListsContinueAndSkip(t *testing.T) {
	for _, w := range []string{"C          continue", "S          skip"} {
		if !strings.Contains(helpText, w) {
			t.Errorf("help is missing %q", w)
		}
	}
}

// drawn is the footer text of hints, without styles.
func drawn(h []hint) string { return ansi.Strip(drawHints(h, false)) }
