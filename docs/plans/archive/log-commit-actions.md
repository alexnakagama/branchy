Status: done 2026-12-10

# Log commit actions (M38)
**Goal:** act on the selected Log commit: revert it, reset the current branch to it, cherry-pick it onto HEAD, check it out detached.   **ADR:** to write, `docs/decisions/0033-log-commit-actions.md`

## Decisions
- Keys in Log: `V` revert, `R` reset (same key and meaning as Reflog), `K` cherry-pick (same as Branches), `o` checkout detached. Each one is per-view, so nothing clashes.
- Revert is a full operation: `C`/`S`/`X` work for it. `Continue`/`Skip` (git) and `continueRefusal`/`skipRefusal` (ui) accept `OpRevert`. `InProgress`, the watcher and `Abort` already handle it.
- Merge commits are refused for revert and cherry-pick ("can't revert a merge commit"), using the graph row's `Parents > 1`.
- Cherry-pick reuses `Runner.CherryPick(ctx, wantHead, []string{hash})`. It needs no new git code.
- Reset gets a single `Runner.Reset(ctx, mode, wantBranch, wantHead, target)` with `ResetSoft|ResetMixed|ResetKeep|ResetHard`. The existing `ResetKeep` becomes a thin wrapper so Reflog is unchanged.
- The mode is picked in a new single-select `components.Choice` modal, then a confirm opens. All reset confirms default to Cancel, and hard is marked destructive. The confirm says the old tip can be recovered from Reflog.
- Detached checkout: `switch --detach --end-of-options <hash>`. The confirm explains detached HEAD. git refuses it when local changes would be overwritten.
- Preconditions for `V`/`K`/`R` follow `integrateRefusal` (op in progress, detached, unborn, tracked changes). Reset with tracked changes is allowed for soft/mixed/keep, and git decides for keep. Hard with tracked changes is allowed but the confirm says "DISCARDS uncommitted changes".
- Rejected: letting the user type the reset mode as text. It's error-prone, and a choice widget can be reused later.

## Assumptions
- `o` is free in Log (it's only `kPop` in Stash). ⚠ The user may prefer another key.
- Revert uses git's default message (`GIT_EDITOR=true`), with no message editor.
- Revert and cherry-pick are refused on a detached HEAD, the same as merge/rebase.
- ⚠ Reset with mode hard also drops staged work. That is accepted, with the explicit confirm.

## Touches
- `internal/git/revert.go` (new), `internal/git/operation.go`, `internal/git/reflog.go` or `internal/git/reset.go` (new), `internal/git/branch_actions.go`
- `internal/ui/components/choice.go` (new), `internal/ui/modal.go`, `internal/ui/integrate.go`, `internal/ui/log.go`, `internal/ui/logactions.go` (new), `internal/ui/keys.go`, `internal/ui/palette_actions.go`
- Tests next to each file, plus `internal/ui/logactions_flow_test.go` (new)
- `docs/keys.md`, `docs/roadmap.md`, `docs/architecture.md`, ADR 0033

## Risks
- `Skip` for a revert: `revert --skip` exists (git ≥2.23), but `resumeState`/`tidyRebaseFiles` were written for rebase/cherry-pick. Check that they are no-ops for revert.
- A Log row can go stale after an auto-refresh. Pass `wantHead` (and `wantBranch`) so the git layer returns `ErrPreviewStale`.
- `selected()` returns `git.Commit` without parents. The merge check needs the row, so add a helper rather than widening `git.Commit`.
