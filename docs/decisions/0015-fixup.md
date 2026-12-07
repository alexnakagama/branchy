# 0015: Fix staged changes into an earlier commit (M18)

Status: accepted (2026-12-07), implemented

Builds on [ADR 0014](0014-interactive-rebase.md).

## Decision
`M` in Status folds the staged changes into a commit the user picks among those of the current branch since the default base.

1. **Engine:** `git commit --fixup=<target>` (hooks run), then the M17 `InteractiveRebase` with a todo that picks everything in order and moves the new commit behind its target as `fixup`. No `--autosquash`: the explicit todo keeps the M17 guards.
2. **Picker:** the rebase view in a fixup mode, which shows the selected commit's diff. Only moving, `enter` and `esc` work.
3. **Refused before committing**, so nothing is left behind: nothing staged, unstaged or conflicted tracked files, an operation in progress, a detached or unborn HEAD, a target outside the range, a branch, base or index that moved since the scan (`FixupScan` pins the index tree), an untracked file the rebase would destroy, and a range already at 200 commits (the `fixup!` commit would not fit). The M17 limits on the range apply.
4. **One path** for every target, the tip included: no separate `--amend`.
5. **Confirm** is destructive (default Cancel): target, commits rewritten, the staged files, how many are pushed, and the reflog entry that undoes it.

## Cost
Nothing is rolled back behind the user's back.

- If the rebase can't start after the commit (a `pre-rebase` hook, a commit hook that changed files), the `fixup!` commit stays on the branch and the error says so. `i` can fold it.
- Changes that undo the whole target stop the rebase: `C` keeps an empty commit, `X` aborts. The error says so.
- A dirty submodule counts as an unstaged change, as for `i`.
- `X` on a conflict aborts the rebase and also leaves the `fixup!` commit at the tip. `S` while it is that commit that conflicts drops the changes (they stay in the reflog).
- Undoing by resetting to the old HEAD also removes the changes from the work tree; the reflog keeps the `fixup!` commit.
- No automatic target (blame-based absorb), no fixup with unstaged changes, no `amend!`/`squash!`.
