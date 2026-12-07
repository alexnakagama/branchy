# 0011: Worktree support (M14)

Status: accepted (2026-12-07)

## Decision
Branchy knows which branches are checked out in other worktrees and refuses actions on them up front. `w` creates a worktree for a branch, and view `6` lists worktrees and can remove or prune them. See M14 in [roadmap.md](../roadmap.md).

Rules:
1. **Awareness costs no extra git call.** `Branch.Worktree` comes from `%(worktreepath)` in the existing `for-each-ref`. A branch is "elsewhere" when it has a worktree path and is not the current branch. Checkout and delete are refused with "checked out in <path>". Merge, rebase, cherry-pick and compare only read the branch, so they stay allowed; rename is allowed because git updates the other worktree's HEAD.
2. **Cleanup skips elsewhere branches**, like the current one.
3. **The list is parsed from `worktree list --porcelain` without `-z`**, because `-z` needs git 2.36 and the minimum is 2.30. This is a deliberate exception to the `-z` rule. A path containing a newline can't be parsed: a record whose `worktree` line is not followed by `HEAD` or `bare` is skipped and reported. A crafted path could still fake a whole record, so every linked entry is checked against git's own registry (`<common-dir>/worktrees/*/gitdir`); unregistered and duplicated ones are dropped. The registry also supplies `locked` and `prunable`, which git 2.30 does not print.
4. **Adding.** A local branch: `worktree add -- <path> <name>`, after checking that `refs/heads/<name>` exists (otherwise git would guess a remote branch or detach at a tag). A remote branch with no local twin: `worktree add --track -b <short> -- <path> <ref>`. A relative path is resolved against the current work tree's root. An existing path is refused, as are control characters and a leading `~` (nothing would expand it).
5. **Removing never uses `--force`.** The target is the entry the user confirmed; its path must equal a listed one exactly, and if its HEAD or branch changed since, it is refused. Refused: the main worktree, the one branchy runs in, a locked one, one whose directory is gone (prune instead) or belongs to another repository, one that contains another worktree or the repository, one with a merge, rebase, bisect or similar in progress, one with modified or untracked files, and one with `assume-unchanged` files or `skip-worktree` files present on disk (git sees no edits to them). Branchy checks the files itself with `--untracked-files=all`: with `status.showUntrackedFiles=no`, git's own check deletes untracked files silently.
6. **Prune** runs `worktree prune` behind a confirm, and is refused if the set of missing worktrees is no longer the one confirmed, or if any entry can't be listed (git would prune it unseen).
7. Remove and prune are destructive confirms (default Cancel). The keys are `d` and `c` (`c` matches cleanup in Branches; `p` is the global pull).

## Why
git refuses to check out or delete a branch that another worktree holds, with a message that appears only after the user tried. Showing it up front, and managing worktrees where the branches are, keeps branches the home screen.

## Cost
- Ignored files (`.env`, build output) in a removed worktree are deleted; the confirm says so.
- Commits that only a detached worktree's HEAD reaches become unreachable when it is removed or pruned; the confirm says so.
- The checks before removing are not atomic: a file written between them and `worktree remove` is covered only by git's own check.
- Branchy reads git's `worktrees/` admin files, an on-disk layout rather than a command's output.
- With `core.ignoreStat=true` every file is `assume-unchanged`, so such worktrees are removed with git, not branchy.
- A branch being rebased or bisected in another worktree has a detached HEAD there, so it is not shown as elsewhere; git still refuses to check it out or delete it.
