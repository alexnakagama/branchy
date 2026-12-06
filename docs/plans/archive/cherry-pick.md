Status: done 2026-12-06

# Cherry-pick (M11)
**Goal:** in the Branches view, `K` lists the selected branch's commits that are not in HEAD. You tick some, confirm, and they are cherry-picked onto HEAD. Conflicts go through the existing `C`/`S`/`X` flow.   **ADR:** `docs/decisions/0008-cherry-pick.md` (task 1)

## Decisions
- The commits are picked in a `components.Checklist` modal (the M10 `c` flow in `internal/ui/cleanup.go`), not in the detail pane. The detail pane is a text viewport; making it a selectable list would be a separate, bigger change.
- Candidates come from `log --cherry-pick --right-only --no-merges --reverse HEAD...<ref>`, oldest first and capped at 200. Commits already applied to HEAD are hidden. Merge commits are left out (they would need `-m`).
- Rows start unticked, and `a` ticks all of them. The confirm is not destructive (`X` undoes the pick) and reads "Cherry-pick N commits from <branch> onto <head>?".
- The git command is plain `git cherry-pick <hash>...`, oldest first. No `-x` (user's choice), and `GIT_EDITOR=true` already comes from the runner.
- The guard follows ADR 0006 rule 1. `CherryPick(ctx, wantHead, hashes)` re-resolves HEAD and refuses with `ErrPreviewStale` if it moved. Each hash must match `hashRe` and be a full-length commit. The checks shared with `prepareIntegration` (in progress, detached, unborn, tracked changes) move into a `preflight` helper in `internal/git/actions.go`.
- `Continue`/`Skip` accept `OpCherryPick`, using `cherry-pick --continue` and `--skip`. `Skip(ctx)` becomes `Skip(ctx, op)`. Revert and `am` stay out of scope.
- Sources: local and remote branches (`checkIntegrationRef`), the same as merge and rebase.

## Assumptions
- `cherry-pick --skip` needs git 2.23, which the 2.30 minimum covers.
- When a pick would be empty (the change is already in HEAD under another patch-id), git stops with the cherry-pick in progress. The banner then offers `S`. We don't pass `--allow-empty` or `--keep-redundant-commits`.
- ⚠ `log -n 200 --reverse` limits first and reverses afterwards, so with more than 200 candidates the checklist shows the newest 200. Its title says "newest 200 of N" in that case.

## Touches
- `internal/git/cherrypick.go` + `cherrypick_test.go` (new), `internal/git/actions.go` (`preflight`, `Continue`, `Skip`), `actions_test.go`
- `internal/ui/cherrypick.go` + `cherrypick_flow_test.go` (new), `internal/ui/integrate.go` (`continueRefusal`, `skipRefusal`, `skipOp`, `opHints`, `bannerFor`), `integrate_test.go`, `keys.go` (`kPick`, help), `msgs.go` (`pickMsg`), `app.go` (Update case), `branches.go` (`branchesKey`)
- `docs/decisions/0008-cherry-pick.md` (new), `docs/roadmap.md`, `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`

## Risks
- A multi-commit pick that stops halfway leaves the earlier commits in place. `X` (`cherry-pick --abort`) undoes all of them, and the banner has to say so.
- Changing `Skip`'s signature touches every call site and the M9 tests. Do it in its own task (3).
- In `integrate_test.go`, three cases expect "finish the cherry-pick outside branchy". Task 4 changes them on purpose.
