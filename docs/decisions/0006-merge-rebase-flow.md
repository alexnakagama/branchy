# 0006: Merge and rebase flow (M9)

Status: accepted (2026-12-06), implemented

## Decision
Make `m` (merge the selected branch into HEAD) and `b` (rebase HEAD onto the selected branch) in the Branches view safe and complete, and let a conflicted merge or rebase be finished without leaving branchy: `C` continues, `S` skips the commit being replayed in a rebase. The full spec is in the M9 section of [roadmap.md](../roadmap.md).

Four rules shape the design:
1. **The confirm shows a git-computed preview, and the mutation refuses if HEAD or the target moved since.** The preview (`git.Integration`) holds the full hashes of HEAD and the target and the counts computed from them with `rev-list`: commits incoming, commits of HEAD's own (the ones a rebase rewrites) and how many of those are already on HEAD's upstream. Right before running, `Merge`/`Rebase` re-resolve both names and refuse with "HEAD or <branch> changed since the preview; refresh" on any difference. "Already up to date" is reported before any confirm opens.
2. **Merge and rebase need a clean tracked tree; untracked files are allowed.** Any staged or unstaged change to a tracked file refuses the operation, even a merge git would allow: `merge --abort` can't always rebuild uncommitted changes. This also overrides `rebase.autoStash` for rebases started from branchy. Untracked files are left to git, which refuses if they would be overwritten. An operation already in progress, a detached HEAD and an unborn branch are refused too.
3. **Continue and skip cover merge and rebase only.** `C` runs `merge --continue` or `rebase --continue` without a confirm (it only finishes what the user staged); `S` runs `rebase --skip` behind a destructive confirm. Both re-check the operation in progress first. Cherry-pick, revert and `am` keep the "finish it outside branchy" banner; `X` still aborts any of them.
4. **No conflict-resolution UI.** Conflicts are resolved in an editor and staged with `space` in the Status view. The banner says which of "resolve and stage" or "C to continue" applies.

## Why
The preview tells the user what will actually happen (fast-forward or merge commit, how many commits get rewritten, whether a force push will be needed) instead of a bare "Merge X into Y?". Counting on hashes and re-checking them before running means the confirm can't describe one history while git acts on another. Refusing on a dirty tree keeps `X` (abort) a reliable way back.

## Cost
- A refusal on any tracked change is stricter than git. It can be relaxed later to "refuse only when the changed paths overlap the merge".
- The stale check is "re-resolve, then run", not atomic: passing the target hash to `git merge` would make the merge commit read "Merge commit 'abc123'" instead of "Merge branch 'feature'". The window is the same size stash already accepts.
- No `--no-ff`/`--squash`/`--ff-only` choice, no strategy options, no interactive rebase and no "rebase the selected branch onto HEAD".

## Implementation notes
- `rev-parse --verify --quiet @{upstream}` exits 1 with no upstream, with an upstream that is configured but gone, and on a detached HEAD (checked on git 2.56); `Integration` reads all three as "nothing pushed".
- Rule 2 is checked twice, in the same order: by the UI (`integrateRefusal`) on fresh state before the confirm, and by `Merge`/`Rebase` right before running (operation in progress, detached, unborn, tracked changes), which closes the window while the confirm is open. Both also pass `--no-autostash`.
- The rebase preview counts what `git rebase` replays (`Integration.Replayed`: `rev-list --no-merges --cherry-pick --left-only`), and says how many merges or already-applied commits are dropped.
- A code review suggested always passing the full ref, expecting git to shorten it in the merge message; on git 2.56 it does not ("Merge branch 'refs/heads/f'"), so the short-name mapping stays.
- `merge` gets the branch's short name when `rev-parse --symbolic-full-name` maps it to exactly the ref (so the message reads "Merge branch 'feature'"); otherwise the full ref.
