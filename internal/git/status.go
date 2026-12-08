package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FileChange is one entry of `git status`.
type FileChange struct {
	Path string
	// OrigPath is the source path of a rename or copy.
	OrigPath string
	// X and Y are the index and work-tree status letters ('.' = unmodified).
	// Untracked files have X = Y = '?'.
	X, Y byte
	// Conflict is true for unmerged entries.
	Conflict bool
}

// Untracked reports whether the file is not tracked by git.
func (f FileChange) Untracked() bool { return f.X == '?' }

// Staged reports whether the index differs from HEAD for this file.
func (f FileChange) Staged() bool { return !f.Conflict && !f.Untracked() && f.X != '.' }

// Unstaged reports whether the work tree differs from the index.
func (f FileChange) Unstaged() bool { return !f.Conflict && !f.Untracked() && f.Y != '.' }

// Status is the parsed result of `git status --porcelain=v2 -z --branch`.
type Status struct {
	// Branch is the branch name, or "" when detached.
	Branch   string
	Detached bool
	// Initial is true before the first commit.
	Initial  bool
	Upstream string
	// UpstreamCounted is set when git reported Ahead and Behind. It is not for
	// an upstream whose branch is gone, where both are meaningless zeros.
	UpstreamCounted bool
	Ahead           int
	Behind          int
	Files           []FileChange
	HasConflict     bool
}

// HasTrackedChanges reports whether any tracked file is staged, modified or
// conflicted. Untracked files don't count.
func (s Status) HasTrackedChanges() bool {
	for _, f := range s.Files {
		if f.Conflict || f.Staged() || f.Unstaged() {
			return true
		}
	}
	return false
}

// Status returns the work-tree status, listing untracked files individually.
func (r Runner) Status(ctx context.Context) (Status, error) {
	res, err := r.Run(ctx, nil, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all", "--no-renames")
	if err != nil {
		return Status{}, err
	}
	return parseStatus(res.Stdout)
}

func parseStatus(out string) (Status, error) {
	var st Status
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			if err := parseStatusHeader(&st, rec); err != nil {
				return Status{}, err
			}
		case '1':
			f := strings.SplitN(rec, " ", 9)
			if len(f) != 9 || len(f[1]) != 2 {
				return Status{}, fmt.Errorf("parse status: malformed entry %q", rec)
			}
			st.Files = append(st.Files, FileChange{Path: f[8], X: f[1][0], Y: f[1][1]})
		case '2':
			f := strings.SplitN(rec, " ", 10)
			if len(f) != 10 || len(f[1]) != 2 || i+1 >= len(recs) || recs[i+1] == "" {
				return Status{}, fmt.Errorf("parse status: malformed rename entry %q", rec)
			}
			i++
			st.Files = append(st.Files, FileChange{Path: f[9], OrigPath: recs[i], X: f[1][0], Y: f[1][1]})
		case 'u':
			f := strings.SplitN(rec, " ", 11)
			if len(f) != 11 || len(f[1]) != 2 {
				return Status{}, fmt.Errorf("parse status: malformed unmerged entry %q", rec)
			}
			st.HasConflict = true
			st.Files = append(st.Files, FileChange{Path: f[10], X: f[1][0], Y: f[1][1], Conflict: true})
		case '?':
			if len(rec) < 3 {
				return Status{}, fmt.Errorf("parse status: malformed untracked entry %q", rec)
			}
			st.Files = append(st.Files, FileChange{Path: rec[2:], X: '?', Y: '?'})
		case '!':
			// ignored files are not requested; skip defensively
		default:
			return Status{}, fmt.Errorf("parse status: unknown entry %q", rec)
		}
	}
	return st, nil
}

func parseStatusHeader(st *Status, rec string) error {
	key, val, _ := strings.Cut(strings.TrimPrefix(rec, "# "), " ")
	switch key {
	case "branch.oid":
		st.Initial = val == "(initial)"
	case "branch.head":
		if val == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = val
		}
	case "branch.upstream":
		st.Upstream = val
	case "branch.ab":
		var a, b string
		if n, _ := fmt.Sscanf(val, "%s %s", &a, &b); n != 2 {
			return fmt.Errorf("parse status: bad branch.ab %q", val)
		}
		ahead, err1 := strconv.Atoi(strings.TrimPrefix(a, "+"))
		behind, err2 := strconv.Atoi(strings.TrimPrefix(b, "-"))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("parse status: bad branch.ab %q", val)
		}
		st.Ahead, st.Behind, st.UpstreamCounted = ahead, behind, true
	}
	return nil
}

// Operation names an in-progress multi-step command.
type Operation string

// In-progress operations that block normal work until finished or aborted.
const (
	OpNone       Operation = ""
	OpMerge      Operation = "merge"
	OpRebase     Operation = "rebase"
	OpAm         Operation = "am"
	OpCherryPick Operation = "cherry-pick"
	OpRevert     Operation = "revert"
)

// InProgress reports a multi-step command that is waiting to be finished.
func (r Runner) InProgress(ctx context.Context) (Operation, error) {
	names := []string{"rebase-merge", "rebase-apply/applying", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer/todo"}
	args := []string{"rev-parse"}
	for _, n := range names {
		args = append(args, "--git-path", n)
	}
	res, err := r.Run(ctx, nil, args...)
	if err != nil {
		return OpNone, err
	}
	paths := strings.Split(strings.TrimRight(res.Stdout, "\n"), "\n")
	if len(paths) != len(names) {
		return OpNone, nil
	}
	exists := func(i int) bool {
		p := paths[i]
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Dir, p)
		}
		_, err := os.Stat(p)
		return err == nil
	}
	switch {
	case exists(0):
		return OpRebase, nil
	case exists(1): // `git am` uses rebase-apply too, marked by "applying"
		return OpAm, nil
	case exists(2):
		return OpRebase, nil
	case exists(3):
		return OpMerge, nil
	case exists(4):
		return OpCherryPick, nil
	case exists(5):
		return OpRevert, nil
	case exists(6):
		// A multi-commit pick or revert whose stopped commit was committed by
		// hand: CHERRY_PICK_HEAD is gone but the sequencer still waits.
		p := paths[6]
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Dir, p)
		}
		if b, err := os.ReadFile(p); err == nil && strings.HasPrefix(string(b), "revert") {
			return OpRevert, nil
		}
		return OpCherryPick, nil
	}
	return OpNone, nil
}

// FileDiff returns the diff for one file. staged selects index-vs-HEAD;
// otherwise it is work-tree-vs-index (untracked files diff against /dev/null).
// External diff drivers and textconv filters are disabled, and the output is
// pinned against user config (`diff.noprefix`, `diff.mnemonicPrefix`,
// `diff.context`, `diff.relative`) so ParsePatch and `git apply` always see
// the same `a/` `b/` format with three lines of context. autoRefreshIndex is
// off because `diff` would otherwise rewrite the index, even with
// GIT_OPTIONAL_LOCKS=0: a read must not take index.lock or look like a change.
func (r Runner) FileDiff(ctx context.Context, f FileChange, staged bool) (string, error) {
	base := []string{"-c", "diff.autoRefreshIndex=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"-U3", "--src-prefix=a/", "--dst-prefix=b/", "--no-relative"}
	var (
		res Result
		err error
	)
	switch {
	case f.Untracked():
		args := append(base, "--no-index", "--", "/dev/null", f.Path)
		res, err = r.RunAllow(ctx, nil, []int{1}, args...)
	case staged:
		args := append(base, "--cached", "-M", "--")
		if f.OrigPath != "" {
			args = append(args, f.OrigPath)
		}
		res, err = r.Run(ctx, nil, append(args, f.Path)...)
	default:
		res, err = r.Run(ctx, nil, append(base, "--", f.Path)...)
	}
	return res.Stdout, err
}
