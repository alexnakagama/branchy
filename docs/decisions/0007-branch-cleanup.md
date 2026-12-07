# 0007: Branch cleanup (M10)

Status: accepted (2026-12-06), implemented

## Decision
Tag local branches that are already merged into the default branch with `merged` in the Branches view, and let `c` delete merged, squash-merged and gone branches in bulk, behind one checklist and one destructive confirm. The full spec is in the M10 section of [roadmap.md](../roadmap.md); the task list is [plans/archive/branch-cleanup.md](../plans/archive/branch-cleanup.md).

Six rules shape the design:
1. **The base is `refs/remotes/<remote>/HEAD`, never what happens to be checked out.** `<remote>` is `origin`, or the only remote if there is just one; the symbolic ref is followed with `symbolic-ref --quiet` and must resolve to a commit. Fallbacks, in order: local `main`, then local `master`. With none of them there is no base: no `merged` tag, and `c` says it can't tell the default branch. `HEAD` is never a base (review finding: every ancestor of the checked-out branch, including the branch it was created from, would count as merged). Results therefore don't change when the user switches branch.
2. **Two tiers of detection.** On every refresh one call (`for-each-ref --merged=<base> refs/heads/`) drives the `merged` tag; it is cheap. Squash-merge and rebase-merge detection costs a few git processes per branch, so it runs only when `c` is pressed, inside a Cmd with its own timeout, and the modal opens only when the scan is done. A branch is squash- or rebase-merged if either check matches:
   - (a) `git cherry <base> <tip>` prints only `-` lines (every commit has a patch-equivalent in the base) and the branch has no merge commits of its own, or
   - (b) the `patch-id --stable` of `diff <merge-base> <tip>` equals the patch-id of some commit in `<merge-base>..<base>`.
   Both read stdout only and write no objects (a listing call must not write to the object database). Every diff pins `--no-ext-diff --no-textconv --no-renames --binary -U3` and the `a/` `b/` prefixes (ADR 0005 rule 3), so user config can't change the ids.
3. **Never candidates:** the checked-out branch, a branch checked out in another worktree, the base itself, the local twin of a remote base (`main` when the base is `origin/main`) and the long-lived names `main`, `master`, `develop`, `trunk`. Remote-tracking branches are never deleted. The `merged` tag follows the same exclusions, except that a branch in another worktree keeps it (next to its `wt` tag).
4. **Pre-ticked:** merged and squash-merged branches. **Unticked:** branches at the base's own commit (`empty`: created, nothing committed yet). **Unticked and red:** gone branches (upstream deleted) that are not merged, since deleting them can lose commits; the confirm says how many of the selected branches are in that state.
5. **Deleting is guarded by the hash from the scan.** Everything goes through `branch -D -- <name>`, because `-d` compares with HEAD and the upstream, not the base. Safety comes from a guard instead: right before each delete the branch is re-resolved and refused if it no longer equals the full hash the scan analysed, or is checked out now (ADR 0006 rule 1, ADR 0004 rule 1). The analysis itself runs on hashes from a single `for-each-ref`, not on names.
6. **Partial failure continues.** One branch that can't be deleted (moved since the scan, checked out in another worktree) doesn't stop the others; the error names the ones that were kept, joined with `errors.Join`.

## Why
Squash and rebase merges leave the branch's commits unreachable from the base, so `git branch --merged` and `-d` never see them and the stale branches pile up. Comparing patch-ids finds them without network access or knowing the forge. Running the expensive part on demand keeps refresh fast, and the stale-hash guard means the list the user ticked is exactly what gets deleted.

## Cost
- Check (b) matches only when the squash merge had no conflicts and the base took the branch's change unmodified; a hand-edited squash is missed and the branch stays. That errs on the safe side. It is skipped when `<merge-base>..<base>` holds more than 2000 commits (old branches fall back to the cherry check and the `gone` flag).
- `patch-id` ignores whitespace, so a squash that differs from the branch only in whitespace counts as a match.
- A branch at the base's own commit is "merged" by git's definition, so it still gets the `merged` tag, but the checklist lists it as `empty` and leaves it unticked.
- `a` in the checklist skips the red rows; they are ticked one by one.
- The guard is check-then-delete, not atomic: a branch that moves in the few milliseconds between the re-check and `branch -D` is deleted. `update-ref -d <ref> <hash>` would close that, but leaves the branch's config section behind.
- One timeout (`localTimeout`) covers the whole scan; on a very large repository it returns an error and no results.
- Every refresh runs a few extra git calls (`DefaultBase`, `MergedInto`) for the tag.
- About 4 git processes per unmerged branch; a repository with hundreds of branches takes a while. Branches could be scanned in parallel later.
- `branch -D` is used, so a mistake in the detection loses commits (they stay in the reflog); the confirm lists the names and defaults to Cancel.

## Implementation notes
- The `merged` tag needs the base's local twin to be excluded; the UI finds it from the branch list (the remote-tracking branch whose ref is the base has `Short` = the twin's name), so no extra git call is made.
- A branch checked out in another worktree is never a candidate ([ADR 0011](0011-worktrees.md)). One checked out after the scan is refused by `branch -D` and reported as kept.
