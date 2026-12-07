# Worktree support (M14)
Status: done 2026-12-07

**Goal:** Branchy knows which branches are checked out in other worktrees and refuses actions on them up front. `w` creates a worktree for a branch, and view `6` lists worktrees and can remove or prune them.   **ADR:** `docs/decisions/0011-worktrees.md`

## Decisions
- `Branch.Worktree` comes from `%(worktreepath)` in the existing `for-each-ref` (`branchFormat`, `branchFields` 7→8). It costs no extra git call. A branch is "elsewhere" when `Worktree != ""` and it isn't `Current`.
- Refused up front with "checked out in <path>": checkout (`enter`) and delete (`d`/`D`). Merge, rebase, `K` and `v` only read the branch, so they stay allowed.
- `CleanupCandidates` skips branches that are elsewhere, the same way it skips the current branch. This replaces the ADR 0007 note that said such branches were "not detected up front".
- The worktree list is parsed from `worktree list --porcelain` without `-z`, because `-z` needs git 2.36 and the minimum is 2.30. Records are split on blank lines and fields are prefix-matched. This is a deliberate deviation from the `-z` rule; the ADR records it.
- `AddWorktree(ctx, path, b)`: for a local branch, `worktree add -- <path> <name>`. For a remote branch with no local twin, `worktree add --track -b <short> -- <path> <remote/x>`, mirroring `SwitchTrack`.
- The prompt default is `../<repo>-<branch>`, with `/` in the branch name turned into `-`. A relative path is resolved against the repo root. The path is refused if it already exists.
- `RemoveWorktree` never uses `--force`. It refuses the main worktree, the worktree branchy runs in, a locked worktree, and a dirty one, including untracked files. Dirtiness is checked with `Runner{Dir: path}.Status` before removing. If git still refuses, its error is shown.
- `PruneWorktrees` runs `worktree prune`. The view shows prunable entries in dim style.
- View `6` keys: `d` removes (destructive confirm, default Cancel) and `c` prunes (confirm). `c` matches cleanup in Branches; `p` is taken by the global pull.

## Assumptions
- ⚠ `git branch -m` on a branch checked out in another worktree updates that worktree's HEAD (git ≥2.30), so rename is not refused. Task 3 checks this; if it's wrong, rename is refused too.
- ⚠ In non-`-z` porcelain, a path containing a newline can't be parsed. Such a record is skipped and named in the error line, not guessed.
- `%(worktreepath)` exists in git 2.30 (it was added in 2.23).
- When branchy runs inside a linked worktree, the main worktree's branch shows as elsewhere. That is correct.

## Touches
- `internal/git/branches.go`, `branches_test.go`, `cleanup.go`, `cleanup_test.go` (modify)
- `internal/git/worktree.go`, `worktree_test.go` (new)
- `internal/ui/branches.go`, `app.go`, `keys.go`, `msgs.go` (modify); `internal/ui/worktrees.go`, `worktrees_test.go` (new)
- `docs/decisions/0011-worktrees.md` (new); `docs/decisions/0007-branch-cleanup.md`, `roadmap.md`, `keys.md`, `architecture.md`, `conventions.md` (modify)

## Risks
- `refresh()` gets a fifth command carrying the same `seq`. A slow `worktree list` must not hold up the other views; it is cheap, but it gets a timeout like the others.
- Removing a worktree deletes a directory outside the repo. The dirty check and the path match against the parsed list (exact string from `ListWorktrees`, never the user's input) are the guard.

## Changed during implementation
Added after testing and review; [ADR 0011](../../decisions/0011-worktrees.md) is the current spec.
- `RemoveWorktree` takes the confirmed `Worktree` and `PruneWorktrees` the confirmed paths; both refuse if that changed.
- Removal also refuses nested worktrees, a bisect, and hidden (`assume-unchanged`/`skip-worktree`) files.
- The list is checked against git's `worktrees/` registry, which also supplies `locked`/`prunable` on git 2.30.
- The header shrinks inactive tabs to numbers when it doesn't fit.
