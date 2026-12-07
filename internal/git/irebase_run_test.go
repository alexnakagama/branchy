package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// featureRepo has main with one commit and a checked-out "feature" with one
// commit per subject, each adding its own file f<i>.
func featureRepo(t *testing.T, subjects ...string) Runner {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	for i, s := range subjects {
		name := "f" + string(rune('0'+i))
		write(t, r, name, name+"\n")
		g(t, r, "add", "--", name)
		g(t, r, "commit", "-q", "--cleanup=verbatim", "-m", s)
	}
	return r
}

func scanRebase(t *testing.T, r Runner) (RebaseScan, []RebaseStep) {
	t.Helper()
	s, err := r.RebaseScan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]RebaseStep, len(s.Commits))
	for i, c := range s.Commits {
		steps[i] = RebaseStep{Action: ActionPick, Commit: c}
	}
	return s, steps
}

// subjects lists main..HEAD, oldest first.
func ownSubjects(t *testing.T, r Runner) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(g(t, r, "log", "--reverse", "--format=%s", "main..HEAD")), "\n")
}

func message(t *testing.T, r Runner, rev string) string {
	t.Helper()
	return strings.TrimRight(g(t, r, "log", "-1", "--format=%B", rev), "\n")
}

func rebaseFilesExist(t *testing.T, r Runner) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(r.Dir, ".git", rebaseDirName))
	return err == nil
}

func mustRebase(t *testing.T, r Runner, s RebaseScan, steps []RebaseStep) {
	t.Helper()
	if err := r.InteractiveRebase(context.Background(), s, steps); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || rebaseFilesExist(t, r) {
		t.Fatalf("rebase left state behind: op=%q", inProgress(t, r))
	}
}

func TestRebaseScan(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one", "two")
	addRemote(t, r)
	g(t, r, "push", "-q", "-u", "origin", "feature")
	commit(t, r, "n.txt", "n\n", "#3 three")

	s, _ := scanRebase(t, r)
	if s.Branch != "feature" || s.Base != "refs/heads/main" || s.Head != revParse(t, r, "HEAD") || s.MergeBase != revParse(t, r, "main") {
		t.Fatalf("scan = %+v", s)
	}
	var subs []string
	pushed := 0
	for _, c := range s.Commits {
		subs = append(subs, c.Subject)
		if s.Pushed[c.Hash] {
			pushed++
		}
	}
	if !slices.Equal(subs, []string{"one", "two", "#3 three"}) || pushed != 2 || s.Pushed[s.Head] {
		t.Errorf("subjects %q pushed %v", subs, s.Pushed)
	}
	if msg, err := r.CommitMessage(ctx, s.Head); err != nil || msg != "#3 three" {
		t.Errorf("CommitMessage = %q, %v", msg, err)
	}
	if _, err := r.CommitMessage(ctx, "--all"); err == nil {
		t.Error("CommitMessage accepted an option")
	}
}

func TestRebaseScanRefusals(t *testing.T) {
	ctx := context.Background()
	refused := func(t *testing.T, r Runner, want string) {
		t.Helper()
		if _, err := r.RebaseScan(ctx); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	t.Run("on base", func(t *testing.T) {
		r := featureRepo(t)
		g(t, r, "switch", "-q", "main")
		refused(t, r, "no commits of its own")
	})
	t.Run("no base", func(t *testing.T) {
		r := featureRepo(t, "one")
		g(t, r, "branch", "-q", "-D", "main")
		refused(t, r, ErrNoBase.Error())
	})
	t.Run("merge in range", func(t *testing.T) {
		r := featureRepo(t, "one")
		g(t, r, "switch", "-q", "-c", "side", "main")
		commit(t, r, "s.txt", "s\n", "side")
		g(t, r, "switch", "-q", "feature")
		g(t, r, "merge", "-q", "--no-edit", "side")
		refused(t, r, "merge commits")
	})
	t.Run("detached", func(t *testing.T) {
		r := featureRepo(t, "one")
		g(t, r, "switch", "-q", "--detach")
		refused(t, r, "detached")
	})
	t.Run("too many", func(t *testing.T) {
		r := featureRepo(t)
		for range maxRebaseCommits + 1 {
			g(t, r, "commit", "-q", "--allow-empty", "-m", "e")
		}
		refused(t, r, "at most 200")
	})
}

func TestInteractiveRebaseReorderDropReword(t *testing.T) {
	r := featureRepo(t, "one", "two", "#3 three")
	s, steps := scanRebase(t, r)
	steps[0], steps[1] = steps[1], steps[0]
	steps[0].Message = "two, reworded\n\n# kept line\n$(touch pwned)"
	steps[1].Action = ActionDrop
	mustRebase(t, r, s, steps)

	// Replayed messages keep their # lines.
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"two, reworded", "#3 three"}) {
		t.Errorf("subjects = %q", got)
	}
	if got := message(t, r, "HEAD~1"); got != steps[0].Message {
		t.Errorf("message = %q", got)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "pwned")); err == nil {
		t.Error("the message reached a shell")
	}
	if revParse(t, r, "main") != s.MergeBase {
		t.Error("the base moved")
	}
}

func TestInteractiveRebaseSquashFixup(t *testing.T) {
	r := featureRepo(t, "one", "two", "three", "four")
	g(t, r, "config", "commit.cleanup", "verbatim")
	g(t, r, "config", "rebase.missingCommitsCheck", "error")
	g(t, r, "config", "rebase.abbreviateCommands", "true")
	g(t, r, "config", "rebase.autoSquash", "true")
	s, steps := scanRebase(t, r)
	steps[0].Message = "one, reworded"
	steps[1].Action = ActionSquash
	steps[2].Action = ActionFixup
	mustRebase(t, r, s, steps)

	if got := ownSubjects(t, r); !slices.Equal(got, []string{"one, reworded", "four"}) {
		t.Fatalf("subjects = %q", got)
	}
	if got := message(t, r, "HEAD~1"); got != "one, reworded\n\ntwo" {
		t.Errorf("squash message = %q", got)
	}
	for _, f := range []string{"f0", "f1", "f2", "f3"} {
		if _, err := os.Stat(filepath.Join(r.Dir, f)); err != nil {
			t.Errorf("%s is gone", f)
		}
	}
}

func TestInteractiveRebaseIgnoresCommitCleanup(t *testing.T) {
	for _, mode := range []string{"strip", "verbatim", "whitespace", "scissors"} {
		t.Run(mode, func(t *testing.T) {
			r := featureRepo(t, "one", "two", "three", "#4 four")
			g(t, r, "config", "commit.cleanup", mode)
			s, steps := scanRebase(t, r)
			steps[1].Action = ActionSquash
			steps[2].Action = ActionDrop
			mustRebase(t, r, s, steps)
			if got := message(t, r, "HEAD~1"); got != "one\n\ntwo" {
				t.Errorf("squash message = %q", got)
			}
			if got := message(t, r, "HEAD"); got != "#4 four" {
				t.Errorf("replayed message = %q", got)
			}
		})
	}
}

// Lines starting with the comment character survive squash, fixup and a
// conflict resolved with Continue.
func TestInteractiveRebaseKeepsCommentLines(t *testing.T) {
	ctx := context.Background()
	t.Run("squash and fixup", func(t *testing.T) {
		for _, comment := range []string{"#", "auto"} {
			r := featureRepo(t, "#1 one\n# body", "#2 two", "three", "x", "#5 five", "six")
			g(t, r, "config", "core.commentChar", comment)
			s, steps := scanRebase(t, r)
			steps[1].Action = ActionSquash
			steps[2].Action = ActionFixup
			steps[3].Action = ActionDrop
			steps[5].Action = ActionFixup
			mustRebase(t, r, s, steps)
			if got := message(t, r, "HEAD~1"); got != "#1 one\n# body\n\n#2 two" {
				t.Errorf("%s: squash message = %q", comment, got)
			}
			if got := message(t, r, "HEAD"); got != "#5 five" {
				t.Errorf("%s: fixup message = %q", comment, got)
			}
		}
	})
	t.Run("continue after a conflict", func(t *testing.T) {
		r := featureRepo(t, "one")
		commit(t, r, "c.txt", "1\n", "two")
		write(t, r, "c.txt", "2\n")
		g(t, r, "add", "--", "c.txt")
		g(t, r, "commit", "-q", "--cleanup=verbatim", "-m", "#123 three")
		s, steps := scanRebase(t, r)
		steps[1].Action = ActionDrop
		var stopped *RebaseStoppedError
		if err := r.InteractiveRebase(ctx, s, steps); !errors.As(err, &stopped) {
			t.Fatalf("err = %v", err)
		}
		write(t, r, "c.txt", "2\n")
		g(t, r, "add", "--", "c.txt")
		if err := r.Continue(ctx, OpRebase); err != nil {
			t.Fatal(err)
		}
		if got := message(t, r, "HEAD"); got != "#123 three" {
			t.Errorf("message = %q", got)
		}
		if rebaseFilesExist(t, r) {
			t.Error("Continue left the files behind")
		}
	})
}

func TestKilledRewordIsNotLost(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one", "two")
	hook := filepath.Join(r.Dir, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nsleep 20\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, steps := scanRebase(t, r)
	steps[0].Message = "uno"
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var stopped *RebaseStoppedError
	if err := r.InteractiveRebase(short, s, steps); !errors.As(err, &stopped) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if err := r.Continue(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"uno", "two"}) {
		t.Errorf("subjects = %q", got)
	}
}

// A commit landing after the checks must not be silently left off the branch.
func TestRebaseStopsIfTheBranchMovedAtStart(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one", "two")
	s, steps := scanRebase(t, r)
	steps[0].Action = ActionDrop
	commit(t, r, "late.txt", "l\n", "late")
	late := revParse(t, r, "HEAD")

	err := r.runRebase(ctx, s, steps)
	if err == nil || !strings.Contains(err.Error(), "the branch changed") || inProgress(t, r) != OpRebase {
		t.Fatalf("err = %v", err)
	}
	if err := r.Abort(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if revParse(t, r, "HEAD") != late || rebaseFilesExist(t, r) {
		t.Error("abort did not restore the late commit and tidy up")
	}
}

func TestOldFilesDontAffectOtherRebases(t *testing.T) {
	ctx := context.Background()
	r := conflictingFeature(t)
	dir := filepath.Join(r.Dir, ".git", rebaseDirName)
	write(t, r, filepath.Join(".git", rebaseDirName, origHeadFile), fakeHash('a'))
	g(t, r, "switch", "-q", "main")
	commit(t, r, "c.txt", "main\n", "main change")
	g(t, r, "switch", "-q", "feature")
	if _, err := r.Run(ctx, nil, "rebase", "main"); err == nil {
		t.Fatal("want a conflict")
	}
	if cfg, ours := r.resumeState(ctx, OpRebase); ours || cfg != nil {
		t.Errorf("another rebase taken for ours: %v", cfg)
	}
	if err := r.Abort(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("old files not removed")
	}
}

func TestInteractiveRebaseOddRepoPath(t *testing.T) {
	r := featureRepo(t, "one", "two")
	odd := filepath.Join(t.TempDir(), `it's $(a) "repo" ;x`)
	if err := os.Rename(r.Dir, odd); err != nil {
		t.Fatal(err)
	}
	r.Dir = odd
	s, steps := scanRebase(t, r)
	steps[0].Message = "uno"
	steps[1].Action = ActionFixup
	mustRebase(t, r, s, steps)
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"uno"}) {
		t.Errorf("subjects = %q", got)
	}
}

func TestInteractiveRebaseRefusals(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one", "two")
	s, steps := scanRebase(t, r)
	steps[1].Action = ActionDrop
	head := s.Head
	unchanged := func(t *testing.T, want string) {
		t.Helper()
		if revParse(t, r, "HEAD") != want || inProgress(t, r) != OpNone {
			t.Error("a refused rebase changed the repository")
		}
	}

	write(t, r, "a.txt", "dirty\n")
	if err := r.InteractiveRebase(ctx, s, steps); !errors.Is(err, ErrTrackedChanges) {
		t.Errorf("dirty: %v", err)
	}
	g(t, r, "checkout", "-q", "--", "a.txt")
	unchanged(t, head)

	g(t, r, "switch", "-q", "-c", "other")
	if err := r.InteractiveRebase(ctx, s, steps); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("another branch at the same commit: %v", err)
	}
	g(t, r, "switch", "-q", "feature")

	// A commit from elsewhere can't be smuggled in through a forged scan.
	forged := s
	forged.Commits = []Commit{s.Commits[0], {Hash: s.MergeBase}}
	if err := r.InteractiveRebase(ctx, forged, []RebaseStep{
		{Action: ActionPick, Commit: forged.Commits[1]}, {Action: ActionDrop, Commit: forged.Commits[0]},
	}); err == nil {
		t.Error("forged scan accepted")
	}
	if err := r.InteractiveRebase(ctx, RebaseScan{}, nil); err == nil {
		t.Error("empty scan accepted")
	}
	unchanged(t, head)

	commit(t, r, "n.txt", "n\n", "new")
	if err := r.InteractiveRebase(ctx, s, steps); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("stale HEAD: %v", err)
	}
	unchanged(t, revParse(t, r, "HEAD"))
}

// conflictingFeature has three commits; the last two change the same line, so
// swapping them conflicts.
func conflictingFeature(t *testing.T) Runner {
	t.Helper()
	r := featureRepo(t, "one")
	commit(t, r, "c.txt", "1\n", "two")
	commit(t, r, "c.txt", "2\n", "three")
	return r
}

func TestInteractiveRebaseConflictThenContinue(t *testing.T) {
	ctx := context.Background()
	r := conflictingFeature(t)
	g(t, r, "config", "commit.cleanup", "verbatim")
	s, steps := scanRebase(t, r)
	steps[1], steps[2] = steps[2], steps[1]
	steps[2].Message = "two, later"
	if err := r.InteractiveRebase(ctx, s, steps); err == nil {
		t.Fatal("want a conflict")
	}
	if inProgress(t, r) != OpRebase || !rebaseFilesExist(t, r) {
		t.Fatal("the rebase and its files must be kept")
	}
	// A scan during the stop must not delete the files.
	if _, err := r.RebaseScan(ctx); err == nil || !rebaseFilesExist(t, r) {
		t.Fatalf("scan mid-rebase: err=%v", err)
	}
	write(t, r, "c.txt", "2\n")
	g(t, r, "add", "--", "c.txt")
	if err := r.Continue(ctx, OpRebase); err == nil {
		// The second commit conflicts too once the order is swapped.
		t.Fatal("want a second conflict")
	}
	write(t, r, "c.txt", "1\n")
	g(t, r, "add", "--", "c.txt")
	if err := r.Continue(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if got := ownSubjects(t, r); inProgress(t, r) != OpNone || !slices.Equal(got, []string{"one", "three", "two, later"}) {
		t.Errorf("subjects = %q", got)
	}
	if _, err := r.RebaseScan(ctx); err != nil || rebaseFilesExist(t, r) {
		t.Errorf("finished files not removed: %v", err)
	}
}

func TestSkipRewordedCommitLeavesOthersAlone(t *testing.T) {
	ctx := context.Background()
	r := conflictingFeature(t)
	s, steps := scanRebase(t, r)
	steps[1], steps[2] = steps[2], steps[1]
	steps[1].Message = "must not land on one"
	if err := r.InteractiveRebase(ctx, s, steps); err == nil {
		t.Fatal("want a conflict")
	}
	// Skipping "three" lets "two" apply; its predecessor must keep its message.
	if err := r.Skip(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"one", "two"}) {
		t.Errorf("subjects = %q", got)
	}
	if revParse(t, r, "HEAD~1") != s.Commits[0].Hash {
		t.Error("the commit before the skipped one was rewritten")
	}
}

func TestSkipSquashTargetStops(t *testing.T) {
	ctx := context.Background()
	r := conflictingFeature(t)
	s, steps := scanRebase(t, r)
	// "three" first (conflicts), with "one" folded into it.
	steps = []RebaseStep{steps[2], steps[0], steps[1]}
	steps[1].Action = ActionSquash
	if err := r.InteractiveRebase(ctx, s, steps); err == nil {
		t.Fatal("want a conflict")
	}
	err := r.Skip(ctx, OpRebase)
	if err == nil || !strings.Contains(err.Error(), "abort the rebase") {
		t.Fatalf("skip = %v", err)
	}
	if err := r.Continue(ctx, OpRebase); err == nil {
		t.Fatal("continue must stay stopped")
	}
	if revParse(t, r, "HEAD") != s.MergeBase || message(t, r, "HEAD") != "base" {
		t.Error("the base commit was rewritten")
	}
	if err := r.Abort(ctx, OpRebase); err != nil || revParse(t, r, "HEAD") != s.Head {
		t.Errorf("abort: %v", err)
	}
}

func TestRewordRejectedByHookIsRetried(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one", "two")
	hook := filepath.Join(r.Dir, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho no way >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, steps := scanRebase(t, r)
	steps[0].Message = "uno"
	err := r.InteractiveRebase(ctx, s, steps)
	if err == nil || !strings.Contains(err.Error(), "no way") || inProgress(t, r) != OpRebase {
		t.Fatalf("err = %v", err)
	}
	if err := r.Skip(ctx, OpRebase); err == nil || !strings.Contains(err.Error(), "C retries") {
		t.Errorf("skip on a failed step: %v", err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if err := r.Continue(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"uno", "two"}) {
		t.Errorf("subjects = %q", got)
	}
}
