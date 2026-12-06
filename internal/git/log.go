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

// Show returns `git show --stat` for a commit hash, plus the patch when patch
// is true.
func (r Runner) Show(ctx context.Context, hash string, patch bool) (string, error) {
	if !hashRe.MatchString(hash) {
		return "", fmt.Errorf("show: invalid commit hash %q", hash)
	}
	args := []string{"show", "--stat", "--no-color", "--no-ext-diff", "--no-textconv", "--format=fuller"}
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
