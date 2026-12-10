package git

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RefKind says what a ref that decorates a commit is.
type RefKind int

// The kinds of Ref.
const (
	RefHead   RefKind = iota // the checked-out branch, or a detached HEAD
	RefLocal                 // another local branch
	RefRemote                // a remote-tracking branch
	RefTag
)

// Ref is a name pointing at a commit. Name is short ("main", "origin/main",
// "v1.0") and untrusted.
type Ref struct {
	Name string
	Kind RefKind
}

// GraphRow is one line of `log --graph`: a commit with the graph drawn in front
// of it, or only the lines joining commits. Commit and Refs are set only when
// IsCommit.
type GraphRow struct {
	Graph    string
	Commit   Commit
	Refs     []Ref
	IsCommit bool
	Parents  int // number of parents; set only when IsCommit
}

// Fields are separated by NUL, which cannot occur in a ref name, author or
// subject, so untrusted text can't shift them. None of them holds a newline,
// so a record is one line, behind git's graph characters.
const (
	graphFields = 7
	graphFormat = "--format=%x00%H%x00%h%x00%an%x00%at%x00%D%x00%s%x00%P%x00"
)

// ListGraph lists up to limit commits with their graph, from HEAD or, when all
// is true, from HEAD and every branch, remote branch and tag. Other refs
// (stashes, notes, prefetched or rewritten history) are not walked. A
// repository with nothing to list gives no rows.
func (r Runner) ListGraph(ctx context.Context, all bool, limit int) ([]GraphRow, error) {
	if limit <= 0 {
		limit = 200
	}
	// An unborn HEAD is an error to `log HEAD`.
	born, err := r.HasCommits(ctx)
	if err != nil || !born && !all {
		return nil, err
	}
	args := logArgs(true, all, born, limit)
	res, err := r.Run(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	return parseGraph(res.Stdout)
}

// logArgs builds a `log` command that prints graphFormat records, up to and
// including `--`, so that paths can be appended. extra holds more options.
func logArgs(graph, all, born bool, limit int, extra ...string) []string {
	args := []string{"log"}
	if graph {
		args = append(args, "--graph")
	}
	// The flags override log.showSignature (which would run gpg and print
	// lines of its own), log.decorate, log.excludeDecoration and
	// i18n.logOutputEncoding.
	args = append(args, "--color=never", "--no-show-signature", "--decorate=full",
		"--decorate-refs=HEAD", "--decorate-refs=refs/heads/", "--decorate-refs=refs/remotes/",
		"--decorate-refs=refs/tags/", "--encoding=UTF-8", graphFormat, "-n", strconv.Itoa(limit))
	if all {
		args = append(args, "--branches", "--remotes", "--tags")
	}
	args = append(args, extra...)
	args = append(args, "--end-of-options")
	if born {
		args = append(args, "HEAD")
	}
	return append(args, "--")
}

func parseGraph(out string) ([]GraphRow, error) {
	var rows []GraphRow
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		// graph, the fields, and what follows the last terminator.
		f := strings.Split(line, "\x00")
		row := GraphRow{Graph: strings.TrimRight(f[0], " ")}
		if len(f) > 1 {
			if len(f) != graphFields+2 || f[graphFields+1] != "" {
				return nil, fmt.Errorf("parse graph: malformed commit line (%d fields)", len(f)-1)
			}
			hash, short := f[1], f[2]
			if !hashRe.MatchString(hash) || !hashRe.MatchString(short) {
				return nil, fmt.Errorf("parse graph: bad commit hash %q", hash)
			}
			// git prints no date for a commit whose author line is broken. One
			// such commit must not hide the rest, so its Date stays zero.
			var date time.Time
			if f[4] != "" {
				ts, err := strconv.ParseInt(f[4], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("parse graph: bad date %q", f[4])
				}
				date = time.Unix(ts, 0)
			}
			row.IsCommit = true
			row.Parents = len(strings.Fields(f[7]))
			row.Commit = Commit{Hash: hash, Short: short, Author: f[3], Date: date, Subject: f[6]}
			row.Refs = parseDecor(f[5])
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// parseDecor reads `%D` as `--decorate=full` prints it. Refs other than
// branches, tags and HEAD (the stash, notes, a remote's HEAD) are dropped.
// They are ordered by kind, so that a cap on how many are shown drops tags
// before branches.
func parseDecor(d string) []Ref {
	var refs []Ref
	// A ref name cannot hold a space, though it may hold a comma.
	for part := range strings.SplitSeq(d, ", ") {
		kind := RefLocal
		if rest, ok := strings.CutPrefix(part, "HEAD -> "); ok {
			part, kind = rest, RefHead
		}
		if part == "HEAD" {
			refs = append(refs, Ref{Name: part, Kind: RefHead})
		} else if name, ok := strings.CutPrefix(part, "refs/heads/"); ok {
			refs = append(refs, Ref{Name: name, Kind: kind})
		} else if name, ok := strings.CutPrefix(part, "refs/remotes/"); ok {
			if !strings.HasSuffix(name, "/HEAD") {
				refs = append(refs, Ref{Name: name, Kind: RefRemote})
			}
		} else if name, ok := strings.CutPrefix(part, "tag: refs/tags/"); ok {
			refs = append(refs, Ref{Name: name, Kind: RefTag})
		}
	}
	slices.SortStableFunc(refs, func(a, b Ref) int { return int(a.Kind - b.Kind) })
	return refs
}
