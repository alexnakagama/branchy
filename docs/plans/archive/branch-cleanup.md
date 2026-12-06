Status: done 2026-12-06

# Branch cleanup (M10)
**Goal:** Tag local branches already merged into the default branch, and let `c` in Branches delete merged, squash-merged and gone branches in bulk, with one confirm.   **ADR:** `docs/decisions/0007-branch-cleanup.md` (written in task 1)

## Decisions
- **Base** = `refs/remotes/<remote>/HEAD`, followed with `symbolic-ref --quiet`, using `origin`, or the only remote if there is just one. Fallbacks in order: local `main`, local `master`; none means no base (HEAD was dropped after review, see ADR 0007). Chosen by the user so results don't depend on what is checked out.
- **Two tiers of detection.**
  - On every refresh, a single `for-each-ref --merged=<base> --format=%(refname)%00 refs/heads/` call drives the `merged` tag. It is cheap.
  - Squash and rebase-merge detection is expensive, so it runs only when `c` is pressed, inside a Cmd.
- **Squash rule.** A branch counts as merged if either check matches:
  - (a) `git cherry <base> <tip>` lists only `-` lines (rebase-merged), or
  - (b) the patch-id of `diff <merge-base> <tip>` equals the patch-id of some commit in `<merge-base>..<base>` (squash-merged).
  - Both read stdout only and write no objects. The commit-tree trick was rejected because a listing call shouldn't write to the object DB.
- **Deleting.** Everything goes through `branch -D -- <name>`, because `-d` checks against HEAD and its upstream, not the base. Safety comes from a guard instead: right before each delete, re-resolve `refs/heads/<name>` and refuse it if it no longer equals the full hash from the scan. This follows the stale-preview rule of ADR 0006 rule 1 and ADR 0004 rule 1.
- **Never candidates:** the current branch, the base itself, and the local twin of a remote base (`main` when the base is `origin/main`). Remote-tracking branches are never deleted either.
- **Pre-ticked:** merged and squash-merged branches. **Unticked and red:** gone branches that aren't merged, since deleting them can lose commits.
- **Partial failure.** The batch continues past a branch that fails, and the error line names the ones that weren't deleted, joined with `errors.Join`.
- **New modal widget** `components.Checklist`, next to `Confirm`, `Prompt` and `Editor`. Accepting it leads to a destructive `Confirm` ("Delete 5 branches?", default Cancel), and that runs one `a.mutate`.

## Assumptions
- ⚠ The `--stable` patch-id of a squash commit matches the combined branch diff only when the squash merge had no conflicts. A conflicted squash-merge is missed and the branch stays unmerged. That errs on the safe side.
- ⚠ To cap the cost of check (b), it is skipped when `<merge-base>..<base>` holds more than 2000 commits. Old branches then fall back to the cherry check and the `gone` flag.
- Key `c` is free in Branches. `c` means commit in Status, but per-view reuse is the existing pattern, like `n` (new branch) and `n` (next hunk).
- A repo with no commits, or with no remote HEAD, main or master, has no base: no `merged` tag, and `c` says it can't tell the default branch. Pressing `c` while busy shows the busy error from `a.mutate`.

## Touches
- `internal/git/cleanup.go` (new), `internal/git/cleanup_test.go` (new)
- `internal/ui/components/checklist.go` (new), `internal/ui/components/components_test.go` (modify)
- `internal/ui/cleanup.go` (new), `internal/ui/cleanup_test.go` (new)
- `internal/ui/app.go` (modify: `modal`, `refresh`, `onBranches`, `modalUpdate`, `modalView`), `internal/ui/msgs.go` (modify), `internal/ui/branches.go` (modify: `render`, `plainTrack`, `branchesKey`), `internal/ui/keys.go` (modify)
- `docs/decisions/0007-branch-cleanup.md` (new), `docs/roadmap.md`, `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md` (modify)

## Risks
- Scanning repos with hundreds of branches spawns about 3 git processes per branch. The scan gets `localTimeout`, and the modal opens only when the scan finishes. If it turns out slow, run the branches in parallel later.
- `git cherry` and patch-id output depend on `diff.*` config, like `diff.noprefix` and `diff.context`. Pass explicit `--no-ext-diff`, `-U3` and the prefixes, the way `FileDiff` does (ADR 0005 rule 3).
