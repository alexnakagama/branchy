package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/branchy/internal/git"
)

// paletteStates are every state that changes what actions() lists, with the
// help sections that document its keys.
var paletteStates = []struct {
	name           string
	view           viewID
	fixup, running bool
	blame          bool
	help           []string
}{
	{name: "branches", view: viewBranches, help: []string{"Branches"}},
	{name: "status", view: viewStatus, help: []string{"Status"}},
	{name: "log", view: viewLog, help: []string{"Log"}},
	{name: "stash", view: viewStash, help: []string{"Stash"}},
	{name: "reflog", view: viewReflog, help: []string{"Reflog"}},
	{name: "worktrees", view: viewWorktrees, help: []string{"Worktrees"}},
	{name: "tags", view: viewTags, help: []string{"Tags"}},
	{name: "compare", view: viewCompare, help: []string{"Compare"}},
	{name: "history", view: viewFileLog, help: []string{"File history"}},
	{name: "blame", view: viewFileLog, blame: true, help: []string{"File history"}},
	{name: "rebase", view: viewRebase, help: []string{"Interactive rebase"}},
	{name: "fixup", view: viewRebase, fixup: true, help: []string{"Interactive rebase"}},
	{name: "running", view: viewRebase, running: true},
}

func paletteState(view viewID, fixup, running, blame bool) *App {
	a := New(".")
	a.view = view
	a.rb.fixup, a.rb.running = fixup, running
	a.fl.blame.on = blame
	return a
}

func TestActionsKeysAreInHelp(t *testing.T) {
	sections := helpSections(helpText)
	for _, s := range paletteStates {
		var words []string
		for _, sec := range sections {
			title, _, _ := strings.Cut(sec, "\n")
			for _, want := range append([]string{"Global", "Lists"}, s.help...) {
				if strings.HasPrefix(title, want) {
					words = append(words, strings.Fields(sec)...)
				}
			}
		}
		words = append(words, "2", "3", "4", "5", "6") // written as "1 - 7"
		for _, x := range paletteState(s.view, s.fixup, s.running, s.blame).actions() {
			if !slices.Contains(words, x.key()) {
				t.Errorf("%s: %q: key %q is not in the help", s.name, x.name, x.key())
			}
		}
	}
}

func TestActionsAreUnique(t *testing.T) {
	for _, s := range paletteStates {
		keys, names := map[string]string{}, map[string]bool{}
		for _, x := range paletteState(s.view, s.fixup, s.running, s.blame).actions() {
			if other, ok := keys[x.key()]; ok {
				t.Errorf("%s: %q and %q share the key %q", s.name, x.name, other, x.key())
			}
			if names[x.name] {
				t.Errorf("%s: %q is listed twice", s.name, x.name)
			}
			keys[x.key()], names[x.name] = x.name, true
		}
	}
}

// Every listed key must reach its handler: the rebase view must not offer the
// ones it swallows.
func TestActionsSurviveRebaseKeys(t *testing.T) {
	for _, s := range paletteStates {
		if s.view != viewRebase {
			continue
		}
		for _, x := range paletteState(s.view, s.fixup, s.running, s.blame).actions() {
			// handleKey takes ctrl+o and | before the view sees them.
			if x.section != sectionGlobal || x.key() == "ctrl+o" || x.key() == "|" {
				continue
			}
			if _, used := paletteState(s.view, s.fixup, s.running, s.blame).rebaseKey(keyMsg(x.key())); used {
				t.Errorf("%s: %q is listed but the view takes %q", s.name, x.name, x.key())
			}
		}
	}
}

func reasons(a *App) map[string]string {
	out := map[string]string{}
	for _, x := range a.actions() {
		out[x.name] = x.reason(a)
	}
	return out
}

func TestActionsReasons(t *testing.T) {
	a := New(".")
	r := reasons(a)
	for name, want := range map[string]string{
		"Switch to branch":     "nothing selected",
		"Continue operation":   "no operation in progress",
		"Abort operation":      "no operation in progress",
		"New branch from HEAD": "",
		"Fetch":                "",
	} {
		if r[name] != want {
			t.Errorf("%q: reason %q, want %q", name, r[name], want)
		}
	}

	a.busy = "fetch"
	r = reasons(a)
	for _, name := range []string{"Fetch", "Push", "New branch from HEAD", "Switch to branch", "Abort operation"} {
		if r[name] != "busy: fetch is running" {
			t.Errorf("%q while busy: reason %q", name, r[name])
		}
	}
	for _, name := range []string{"Quit", "Go to Status", "Show help"} {
		if r[name] != "" {
			t.Errorf("%q while busy: reason %q", name, r[name])
		}
	}

	a.busy, a.repoLoaded = "", true
	r = reasons(a)
	if r["Push"] != "" || r["Pull (fast-forward only)"] != "no upstream" {
		t.Errorf("no upstream: push %q, pull %q", r["Push"], r["Pull (fast-forward only)"])
	}
	a.repo.Detached = true
	if r = reasons(a); r["Push"] != "HEAD is detached" {
		t.Errorf("detached: push %q", r["Push"])
	}
	a.op = git.OpMerge
	if r = reasons(a); r["Abort operation"] != "" || r["Continue operation"] != "" || r["Skip commit"] == "" {
		t.Errorf("merging: abort %q, continue %q, skip %q", r["Abort operation"], r["Continue operation"], r["Skip commit"])
	}
}

// Pins each name to the key it replays: a wrong binding would run another
// action under this label.
func TestActionsRunTheNamedKey(t *testing.T) {
	global := map[string]string{
		"Go to Branches": "1", "Go to Status": "2", "Go to Log": "3", "Go to Stash": "4",
		"Go to Reflog": "5", "Go to Worktrees": "6", "Go to Tags": "7", "Switch pane": "tab", "Refresh": "r",
		"Fetch": "f", "Pull (fast-forward only)": "p", "Push": "P", "Force push (with lease)": "F",
		"Continue operation": "C", "Skip commit": "S", "Abort operation": "X",
		"Show help": "?", "Quit": "q", "Toggle mouse": "ctrl+o",
		"Toggle split diff": "|",
	}
	views := map[string]map[string]string{
		"branches": {"Switch to branch": "enter", "New branch from HEAD": "n", "Rename branch": "R",
			"Delete branch": "d", "Force delete branch": "D", "Set upstream": "u", "Merge into HEAD": "m",
			"Rebase HEAD onto branch": "b", "Interactive rebase": "i", "Cherry-pick commits from branch": "K",
			"Clean up old branches": "c", "New worktree for branch": "w", "Compare branch with base": "v",
			"Tag this branch": "t", "Open pull request": "o", "Filter the list": "/"},
		"status": {"Stage or unstage file": "space", "Stage all changes": "a", "Discard all changes to file": "x",
			"Commit": "c", "Amend last commit": "A", "Fix up an earlier commit": "M", "Stash all changes": "s",
			"File history": "L", "Take our side of conflict": "O", "Take their side of conflict": "T", "Open conflict in editor": "e",
			"Filter the list": "/"},
		"log": {"File history": "L", "Toggle patch or stat": "enter", "Show HEAD or all history": "a", "Copy commit hash": "y",
			"New branch at commit": "n", "Tag this commit": "t", "Revert commit": "V",
			"Cherry-pick onto HEAD": "K", "Reset current branch here": "R", "Check out commit (detached)": "o",
			"Search history": "ctrl+f", "Filter the list": "/"},
		"stash": {"Apply stash": "enter", "Pop stash": "o", "Drop stash": "d", "Stash all changes": "s",
			"Filter the list": "/"},
		"reflog": {"Toggle patch or stat": "enter", "New branch at entry": "n",
			"Reset current branch to entry": "R", "Filter the list": "/"},
		"worktrees": {"Remove worktree": "d", "Prune missing worktrees": "c", "Filter the list": "/"},
		"tags": {"New tag at HEAD": "n", "Push tag": "P", "Push all tags": "T", "Delete tag": "d",
			"Delete tag locally and on a remote": "D", "Go to tagged commit": "enter", "Filter the list": "/"},
		"compare": {"File history": "L", "Toggle compare base": "t", "Back to Branches": "esc", "Filter the list": "/"},
		"rebase": {"Pick commit": "p", "Squash commit": "s", "Fix up commit": "f", "Drop commit": "d",
			"Reword commit": "r", "Move commit down": "J", "Move commit up": "K",
			"Run the rebase plan": "enter", "Discard plan and go back": "esc"},
		"history": {"Blame file": "B", "Back": "esc", "Filter the list": "/"},
		"blame": {"Show commit in history": "enter", "Blame parent": ",", "Back to history": "B",
			"Filter the list": "/"},
		"fixup":   {"Fold staged changes into commit": "enter", "Back to Status": "esc"},
		"running": {},
	}
	for _, s := range paletteStates {
		viewCount := 0
		for _, x := range paletteState(s.view, s.fixup, s.running, s.blame).actions() {
			want := views[s.name]
			if x.section == sectionGlobal {
				want = global
			} else {
				viewCount++
			}
			if x.key() != want[x.name] {
				t.Errorf("%s: %q replays %q, want %q", s.name, x.name, x.key(), want[x.name])
			}
		}
		if viewCount != len(views[s.name]) {
			t.Errorf("%s: %d view actions, want %d", s.name, viewCount, len(views[s.name]))
		}
	}
}

func TestTagActionsAvailability(t *testing.T) {
	a := paletteState(viewTags, false, false, false)
	r := reasons(a)
	for name, want := range map[string]string{
		"New tag at HEAD":     "",
		"Push all tags":       "",
		"Push tag":            "nothing selected",
		"Delete tag":          "nothing selected",
		"Go to tagged commit": "nothing selected",
		"Go to Tags":          "",
	} {
		if got, ok := r[name]; !ok || got != want {
			t.Errorf("%q: reason %q (listed %v), want %q", name, got, ok, want)
		}
	}
	for view, name := range map[viewID]string{viewLog: "Tag this commit", viewBranches: "Tag this branch"} {
		if _, ok := reasons(paletteState(view, false, false, false))[name]; !ok {
			t.Errorf("view %d: %q is not offered", view, name)
		}
	}
}
