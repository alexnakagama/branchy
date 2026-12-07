package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Branch is a local or remote-tracking branch.
type Branch struct {
	// Name is the display name: "main" or "origin/main".
	Name string
	// Ref is the full ref name, e.g. "refs/heads/main".
	Ref string
	// Remote is the remote name for remote-tracking branches, "" for local.
	Remote string
	// Short is Name without the remote prefix ("main" for "origin/main").
	Short    string
	Hash     string
	Upstream string
	Ahead    int
	Behind   int
	// Gone is true when the configured upstream no longer exists.
	Gone    bool
	Date    time.Time
	Subject string
	Current bool
	// Worktree is the path of the worktree that has the branch checked out,
	// "" when none does. It is set for the current branch too.
	Worktree string
}

// Elsewhere reports whether b is checked out in a worktree other than this one.
func (b Branch) Elsewhere() bool { return b.Worktree != "" && !b.Current }

// IsRemote reports whether b is a remote-tracking branch.
func (b Branch) IsRemote() bool { return b.Remote != "" }

// Every field is terminated by NUL, which cannot occur in a ref name, subject
// or author, so untrusted text can't shift fields or split records. Records
// are recovered by counting fields.
const (
	branchFields = 8
	branchFormat = "%(refname)%00%(objectname:short)%00%(upstream:short)%00" +
		"%(upstream:track)%00%(committerdate:unix)%00%(HEAD)%00%(subject)%00%(worktreepath)%00"
)

// splitFields splits NUL-terminated output into records of n fields. git
// prints a newline after each record, which lands at the start of the next
// record's first field and is trimmed.
func splitFields(out string, n int, what string) ([][]string, error) {
	if out == "" {
		return nil, nil
	}
	parts := strings.Split(out, "\x00")
	if parts[len(parts)-1] != "" && strings.TrimSpace(parts[len(parts)-1]) != "" {
		return nil, fmt.Errorf("parse %s: truncated output", what)
	}
	parts = parts[:len(parts)-1]
	if len(parts)%n != 0 {
		return nil, fmt.Errorf("parse %s: malformed output (%d fields, want a multiple of %d)", what, len(parts), n)
	}
	recs := make([][]string, 0, len(parts)/n)
	for i := 0; i < len(parts); i += n {
		rec := parts[i : i+n]
		rec[0] = strings.TrimPrefix(rec[0], "\n")
		recs = append(recs, rec)
	}
	return recs, nil
}

// ListBranches returns local branches followed by remote-tracking branches.
func (r Runner) ListBranches(ctx context.Context) ([]Branch, error) {
	res, err := r.Run(ctx, nil, "for-each-ref", "--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	remotes, err := r.Remotes(ctx)
	if err != nil {
		return nil, err
	}
	return parseBranches(res.Stdout, remotes)
}

// Remotes lists the configured remote names.
func (r Runner) Remotes(ctx context.Context) ([]string, error) {
	res, err := r.Run(ctx, nil, "remote")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(res.Stdout, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

// CurrentBranch returns the checked-out branch name. detached is true (and
// name empty) when HEAD points at a commit rather than a branch. An unborn
// branch in an empty repository is returned by name.
func (r Runner) CurrentBranch(ctx context.Context) (name string, detached bool, err error) {
	// Not --short: it answers "heads/main" when a tag is also called "main".
	// Only the newline is trimmed, since a name may end in a Unicode space.
	res, err := r.RunAllow(ctx, nil, []int{1}, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", false, err
	}
	name = strings.TrimPrefix(strings.TrimSuffix(res.Stdout, "\n"), "refs/heads/")
	return name, name == "", nil
}

// HasCommits reports whether HEAD points at a commit.
func (r Runner) HasCommits(ctx context.Context) (bool, error) {
	res, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

func parseBranches(out string, remotes []string) ([]Branch, error) {
	recs, err := splitFields(out, branchFields, "branches")
	if err != nil {
		return nil, err
	}
	var branches []Branch
	for _, f := range recs {
		ts, err := strconv.ParseInt(f[4], 10, 64)
		if err != nil && f[4] != "" {
			return nil, fmt.Errorf("parse branches: bad date %q", f[4])
		}
		b := Branch{
			Ref: f[0], Hash: f[1], Upstream: f[2], Subject: f[6],
			Current: f[5] == "*", Worktree: f[7],
		}
		if f[4] != "" {
			b.Date = time.Unix(ts, 0)
		}
		b.Ahead, b.Behind, b.Gone = parseTrack(f[3])
		switch {
		case strings.HasPrefix(f[0], "refs/heads/"):
			b.Name = strings.TrimPrefix(f[0], "refs/heads/")
			b.Short = b.Name
		case strings.HasPrefix(f[0], "refs/remotes/"):
			b.Name = strings.TrimPrefix(f[0], "refs/remotes/")
			if b.Name == "" || strings.HasSuffix(b.Name, "/HEAD") {
				continue // origin/HEAD is a symbolic alias, not a branch
			}
			b.Remote, b.Short = splitRemote(b.Name, remotes)
		default:
			continue
		}
		branches = append(branches, b)
	}
	return branches, nil
}

// splitRemote splits "origin/feature/x" into ("origin", "feature/x"), using the
// longest matching configured remote so remotes containing "/" work.
func splitRemote(name string, remotes []string) (remote, short string) {
	best := ""
	for _, rm := range remotes {
		if strings.HasPrefix(name, rm+"/") && len(rm) > len(best) {
			best = rm
		}
	}
	if best == "" {
		best, _, _ = strings.Cut(name, "/")
	}
	return best, strings.TrimPrefix(name, best+"/")
}

// parseTrack parses %(upstream:track): "", "[gone]", "[ahead 1]",
// "[behind 2]" or "[ahead 1, behind 2]".
func parseTrack(s string) (ahead, behind int, gone bool) {
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	if s == "gone" {
		return 0, 0, true
	}
	for _, part := range strings.Split(s, ", ") {
		kind, num, ok := strings.Cut(part, " ")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		switch kind {
		case "ahead":
			ahead = n
		case "behind":
			behind = n
		}
	}
	return ahead, behind, false
}
