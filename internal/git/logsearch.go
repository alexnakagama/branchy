package git

import (
	"context"
	"errors"
)

// LogQuery narrows a history search. The fields that are set must all match,
// ignoring case.
type LogQuery struct {
	Text    string // pattern in the commit message
	Author  string // pattern in the author name or email
	Pickaxe string // literal text whose number of occurrences a commit changed
	Regex   string // pattern in the lines a commit added or removed
	Path    string // file or directory a commit touched
}

// Empty reports whether q has nothing to search for.
func (q LogQuery) Empty() bool { return q == LogQuery{} }

// HeadCommit returns the id of the commit HEAD points at. It is an error on an
// unborn HEAD.
func (r Runner) HeadCommit(ctx context.Context) (string, error) {
	return r.resolveCommit(ctx, "HEAD")
}

// SearchLog lists up to limit commits matching q, from HEAD or, when all is
// true, from the refs ListGraph walks. The rows have no graph, as its lanes
// would be broken between matches.
func (r Runner) SearchLog(ctx context.Context, q LogQuery, all bool, limit int) ([]GraphRow, error) {
	if q.Empty() {
		return nil, errors.New("search log: empty query")
	}
	if limit <= 0 {
		limit = 200
	}
	// An unborn HEAD is an error to `log HEAD`.
	born, err := r.HasCommits(ctx)
	if err != nil || !born && !all {
		return nil, err
	}
	// Values are attached to their option, so one starting with "-" can't be
	// read as another. textconv filters would run commands.
	extra := []string{"--regexp-ignore-case", "--no-textconv"}
	if q.Text != "" {
		extra = append(extra, "--grep="+q.Text)
	}
	if q.Author != "" {
		extra = append(extra, "--author="+q.Author)
	}
	if q.Pickaxe != "" {
		extra = append(extra, "-S"+q.Pickaxe)
	}
	if q.Regex != "" {
		extra = append(extra, "-G"+q.Regex)
	}
	args := logArgs(false, all, born, limit, extra...)
	if q.Path != "" {
		args = append(args, q.Path)
	}
	res, err := r.Run(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	return parseGraph(res.Stdout)
}
