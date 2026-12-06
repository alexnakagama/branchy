# 0004: Stash view (M7)

Status: accepted (2026-12-06), implemented

## Decision
Add a fourth view (key `4`) listing stashes, plus `s` to stash from the Status view and an optional "stash and switch" confirm when a checkout fails on a dirty tree. The full spec is in the M7 section of [roadmap.md](../roadmap.md).

Four rules shape the design:
1. **Stashes are identified by commit hash, never by `stash@{N}`.** Indexes shift after every push or drop. Before apply, pop or drop, the runner re-lists stashes and resolves the hash to the current index. If the hash is gone it fails with "stash changed, refresh" and does nothing.
2. **Untracked files are included** (`-u`); ignored files never are.
3. **Apply and pop use `--index`** so staged state returns. A refusal from git is shown as is; there is no silent retry without `--index`.
4. **No `git stash show`.** `--include-untracked` there needs git 2.32 and the minimum is 2.30. The detail pane is built from `git diff <hash>^1 <hash>` (tracked changes) plus `git ls-tree -r --name-only <hash>^3` (untracked files, when `^3` exists).

## Why
Hash identification removes a whole class of "acted on the wrong stash" bugs, which matters because drop is destructive. Not parsing `stash show` keeps the supported git range unchanged.

## Cost
Each mutating stash action runs one extra `stash list` first. Stash support is limited to whole-tree stashes: no pathspecs, `--keep-index`, `stash branch` or renaming.

## Implementation notes
- `stash push -u` must run without `GIT_LITERAL_PATHSPECS=1`; otherwise git records the untracked files in the stash but leaves them in the work tree.
- Apply and pop run on the commit hash (`stash apply --index <hash>`), after checking the hash is still listed; drop resolves the index right before use. Pop is apply then drop, so a failed or conflicted apply keeps the stash.
