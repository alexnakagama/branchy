# 0008: Cherry-pick (M11)

Status: accepted (2026-12-06)

## Decision
`K` in the Branches view lists the selected branch's commits that are not in HEAD, lets the user tick some, and cherry-picks them onto HEAD after a confirm. Conflicts go through the existing `C`/`S`/`X` flow (ADR 0006). The plan is [plans/archive/cherry-pick.md](../plans/archive/cherry-pick.md).

Rules:
1. **A checklist modal, not the detail pane.** The commits are picked in a `components.Checklist` (the M10 flow). The detail pane is a text viewport; making it a selectable list is a bigger, separate change.
2. **Candidates** come from `log --cherry-pick --right-only --no-merges --reverse HEAD...<ref>`: oldest first, commits already applied to HEAD hidden, merge commits left out (they would need `-m`). Capped at 200; with more, the checklist shows the newest 200 and says so ("newest 200 of N").
3. **Rows start unticked**, and `a` ticks all of them. The confirm is not destructive (`X` undoes the pick) and names the count, the branches and the first subjects.
4. **Plain `git cherry-pick <hash>...`**, oldest first. No `-x`, no `--allow-empty`, no `--keep-redundant-commits`. `GIT_EDITOR=true` comes from the runner.
5. **Guarded by the hashes from the scan** (ADR 0006 rule 1). `CherryPick(ctx, wantHead, hashes)` re-resolves HEAD and refuses with `ErrPreviewStale` if it moved. Each hash must be a full-length hex commit id (`hashRe`, 40 or 64 characters), and goes after `--end-of-options`, so nothing can be read as an option or a revision expression. The checks shared with merge and rebase (operation in progress, detached, unborn, tracked changes) live in one `preflight` helper.
6. **`C` and `S` accept a cherry-pick.** `Continue` runs `cherry-pick --continue`, `Skip(ctx, op)` runs `--skip` for a rebase or a cherry-pick. Revert and `am` stay out of scope.
7. **Sources** are local and remote-tracking branches (`checkIntegrationRef`), as for merge and rebase.

## Why
Picking from the branch you are looking at is the common case, and the checklist already exists. Resolving the candidates with git's own patch-id filter avoids offering commits that would apply as empty.

## Cost
- A multi-commit pick that stops halfway leaves the earlier commits in place. `X` (`cherry-pick --abort`) undoes all of them; the banner says so.
- A pick that would be empty (the change is in HEAD under another patch-id) stops with the cherry-pick in progress; the banner offers `S`.
- Over 200 candidates, the oldest ones are not shown (`log -n` limits before `--reverse`).
- The guard is check-then-run, not atomic.
