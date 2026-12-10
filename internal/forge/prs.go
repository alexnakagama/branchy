package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// listTimeout bounds one `gh pr list` call.
const listTimeout = 10 * time.Second

// ListPRs returns the repository's recent pull requests by head branch.
func (c Client) ListPRs(ctx context.Context) (map[string]PR, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	out, err := c.run(ctx, "pr", "list", "--state", "all", "--limit", "200",
		"--json", "number,title,url,state,isDraft,headRefName,reviewDecision,statusCheckRollup")
	if err != nil {
		return nil, err
	}
	return parsePRs(out)
}

// PRState is the lifecycle state of a pull request. A higher value is preferred
// when several pull requests share a branch.
type PRState int

const (
	Closed PRState = iota
	Merged
	Open
)

// CheckState is the combined result of a pull request's CI checks.
type CheckState int

const (
	None CheckState = iota
	Pending
	Pass
	Fail
)

// PR is a pull request as shown next to its head branch.
type PR struct {
	Number int
	Title  string
	URL    string
	Branch string
	State  PRState
	Draft  bool
	// Review is GitHub's reviewDecision: "APPROVED", "CHANGES_REQUESTED",
	// "REVIEW_REQUIRED" or "".
	Review string
	Checks CheckState
}

// check is one statusCheckRollup item: a CheckRun has Status and Conclusion, a
// StatusContext has State.
type check struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

func (c check) state() CheckState {
	if c.State != "" {
		switch c.State {
		case "SUCCESS":
			return Pass
		case "PENDING", "EXPECTED":
			return Pending
		}
		return Fail
	}
	if c.Status != "COMPLETED" {
		return Pending
	}
	switch c.Conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return Pass
	}
	return Fail
}

// foldChecks returns Fail if any check failed, else Pending if any is still
// running, else Pass. No checks is None.
func foldChecks(checks []check) CheckState {
	out := None
	for _, c := range checks {
		switch s := c.state(); {
		case s == Fail:
			return Fail
		case s == Pending:
			out = Pending
		case out == None:
			out = Pass
		}
	}
	return out
}

// parsePRs parses `gh pr list --json` output into one PR per head branch:
// open over merged over closed, then the highest number.
func parsePRs(b []byte) (map[string]PR, error) {
	var raw []struct {
		Number            int     `json:"number"`
		Title             string  `json:"title"`
		URL               string  `json:"url"`
		State             string  `json:"state"`
		IsDraft           bool    `json:"isDraft"`
		HeadRefName       string  `json:"headRefName"`
		ReviewDecision    string  `json:"reviewDecision"`
		StatusCheckRollup []check `json:"statusCheckRollup"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("parse pull requests: %w", err)
	}
	states := map[string]PRState{"OPEN": Open, "MERGED": Merged, "CLOSED": Closed}
	out := make(map[string]PR, len(raw))
	for _, r := range raw {
		state, ok := states[r.State]
		if !ok {
			return nil, fmt.Errorf("parse pull requests: #%d has unknown state %q", r.Number, r.State)
		}
		if old, ok := out[r.HeadRefName]; ok && (old.State > state || old.State == state && old.Number > r.Number) {
			continue
		}
		out[r.HeadRefName] = PR{
			Number: r.Number,
			Title:  r.Title,
			URL:    r.URL,
			Branch: r.HeadRefName,
			State:  state,
			Draft:  r.IsDraft,
			Review: r.ReviewDecision,
			Checks: foldChecks(r.StatusCheckRollup),
		}
	}
	return out, nil
}
