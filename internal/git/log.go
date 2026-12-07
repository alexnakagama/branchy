package git

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Commit is one entry of a commit listing.
type Commit struct {
	Hash    string
	Short   string
	Author  string
	Date    time.Time
	Subject string
}

const (
	commitFields = 5
	commitFormat = "--format=%H%x00%h%x00%an%x00%at%x00%s%x00"
)

// ListCommits lists up to limit commits for a revision or range such as
// "HEAD" or "HEAD..feature". rev is passed after --end-of-options, so it can
// never be read as a flag.
func (r Runner) ListCommits(ctx context.Context, rev string, limit int) ([]Commit, error) {
	if rev == "" {
		return nil, fmt.Errorf("list commits: empty revision")
	}
	if limit <= 0 {
		limit = 200
	}
	res, err := r.Run(ctx, nil, "log", commitFormat, "-n", strconv.Itoa(limit), "--end-of-options", rev, "--")
	if err != nil {
		return nil, err
	}
	return parseCommits(res.Stdout)
}

func parseCommits(out string) ([]Commit, error) {
	recs, err := splitFields(out, commitFields, "log")
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, f := range recs {
		ts, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse log: bad date %q", f[3])
		}
		commits = append(commits, Commit{Hash: f[0], Short: f[1], Author: f[2], Date: time.Unix(ts, 0), Subject: f[4]})
	}
	return commits, nil
}

var hashRe = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// CommitInfo describes one commit, for the header of its detail pane. The text
// fields are untrusted.
type CommitInfo struct {
	Hash, Short string
	Parents     []string // full hashes; empty for a root commit

	Author, AuthorEmail       string
	AuthorDate                time.Time
	Committer, CommitterEmail string
	CommitDate                time.Time

	// Refs are the full names pointing at the commit, as `log` decorates
	// them: "HEAD -> refs/heads/main", "tag: refs/tags/v1", "HEAD".
	Refs []string
	// Message is the whole commit message; Notes are the commit's git notes.
	Message, Notes string
}

const (
	infoFields = 12
	infoFormat = "--format=%H%x00%h%x00%P%x00%an%x00%ae%x00%ad%x00%cn%x00%ce%x00%cd%x00%D%x00%B%x00%N%x00"
)

// CommitInfo reads the commit with the given hash.
func (r Runner) CommitInfo(ctx context.Context, hash string) (CommitInfo, error) {
	if !hashRe.MatchString(hash) {
		return CommitInfo{}, fmt.Errorf("commit info: invalid commit hash %q", hash)
	}
	// The flags override log.showSignature (which would run gpg and print
	// before the record), log.decorate and log.date.
	res, err := r.Run(ctx, nil, "log", "-1", "--no-show-signature", "--decorate=full", "--date=raw", "--notes", infoFormat,
		"--end-of-options", hash, "--")
	if err != nil {
		return CommitInfo{}, err
	}
	return parseCommitInfo(res.Stdout)
}

func parseCommitInfo(out string) (CommitInfo, error) {
	recs, err := splitFields(out, infoFields, "commit info")
	if err != nil {
		return CommitInfo{}, err
	}
	if len(recs) != 1 {
		return CommitInfo{}, fmt.Errorf("parse commit info: %d records, want 1", len(recs))
	}
	f := recs[0]
	c := CommitInfo{
		Hash: f[0], Short: f[1], Parents: strings.Fields(f[2]),
		Author: f[3], AuthorEmail: f[4], Committer: f[6], CommitterEmail: f[7],
		Message: strings.TrimRight(f[10], "\n"), Notes: strings.TrimRight(f[11], "\n"),
	}
	for _, d := range []struct {
		field string
		to    *time.Time
	}{{f[5], &c.AuthorDate}, {f[8], &c.CommitDate}} {
		when, err := parseRawDate(d.field)
		if err != nil {
			return CommitInfo{}, fmt.Errorf("parse commit info: %w", err)
		}
		*d.to = when
	}
	if f[9] != "" {
		c.Refs = strings.Split(f[9], ", ") // a ref name cannot hold a space
	}
	return c, nil
}

// parseRawDate reads `--date=raw`, "<unix seconds> <+hhmm>", keeping the zone
// the commit was made in. A zone that makes no sense becomes UTC: history holds
// such commits, and they must still be readable.
func parseRawDate(s string) (time.Time, error) {
	secs, zone, _ := strings.Cut(s, " ")
	ts, err := strconv.ParseInt(secs, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("bad date %q", s)
	}
	loc := time.UTC
	if len(zone) == 5 && (zone[0] == '+' || zone[0] == '-') {
		if n, err := strconv.ParseUint(zone[1:], 10, 16); err == nil && n/100 < 24 && n%100 < 60 {
			offset := int(n/100)*3600 + int(n%100)*60
			if zone[0] == '-' {
				offset = -offset
			}
			loc = time.FixedZone("", offset)
		}
	}
	return time.Unix(ts, 0).In(loc), nil
}

// Show returns the diffstat of a commit, plus the patch when patch is true.
// The commit's own header is left out; see CommitInfo.
func (r Runner) Show(ctx context.Context, hash string, patch bool) (string, error) {
	if !hashRe.MatchString(hash) {
		return "", fmt.Errorf("show: invalid commit hash %q", hash)
	}
	args := []string{"show", "--stat", "--no-color", "--no-ext-diff", "--no-textconv",
		"--no-show-signature", "--src-prefix=a/", "--dst-prefix=b/", "--format="}
	if patch {
		args = append(args, "--patch")
	}
	res, err := r.Run(ctx, nil, append(args, "--end-of-options", hash)...)
	return res.Stdout, err
}

// LastMessage returns the full message of HEAD, for amending.
func (r Runner) LastMessage(ctx context.Context) (string, error) {
	res, err := r.Run(ctx, nil, "log", "-1", "--format=%B")
	return strings.TrimRight(res.Stdout, "\n"), err
}
