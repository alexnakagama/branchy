# 0014: Interactive rebase of the current branch (M17)

Status: accepted (2026-12-07), implemented

Builds on [ADR 0006](0006-merge-rebase-flow.md).

## Decision
`i` on the current branch opens a "clean up before push" view of its commits since the default base. The user reorders, squashes, fixes up, rewords and drops them, then branchy runs it as one `git rebase -i`.

1. **Range:** `merge-base(HEAD, DefaultBase)..HEAD`. Refused with no base, with no commits of its own, with a merge commit in the range, or with more than 200 commits.
2. **Feeding the todo:** branchy writes the todo and runs `rebase -i` with `GIT_SEQUENCE_EDITOR="cp '<todo>'"`; git appends the path. No helper subcommand.
3. **Reword:** `pick <hash>` followed by an `exec git commit --amend --only -F '<msgfile>'`. A `reword` line would give every commit the same editor.
4. **Squash:** a plain `squash` line; `GIT_EDITOR=true` accepts git's combined message.
5. **Files** live in `$(git rev-parse --git-path branchy-rebase)/` (per worktree, mode 0700), so they survive a conflict stop. The directory is removed when no rebase is in progress.
6. **Guard:** the run takes the scan the user saw. It refuses if the branch, HEAD or the merge-base moved, if the steps are not exactly the commits of the range, and applies the ADR 0006 preflight.
7. **Confirm** is destructive (default Cancel), counts the commits rewritten and those already pushed, and names the reflog as the undo.
8. **Conflicts** use the existing `C`/`S`/`X`.

## Safety guards in the todo
Each stops the rebase rather than act on the wrong commit.

- **Moved branch.** git generates its todo after branchy's checks, and ours replaces it, so a commit made in between would be dropped. The first line is an `exec` that fails unless the rebase started from the scanned branch and HEAD.
- **Vanished commit.** `S` (or a commit that ends up empty) removes a commit but git still runs the lines after it: a reword's amend would rename the commit *before*, and a squash would fold into it, possibly into the base. So HEAD is recorded before a `pick` that is reworded or squashed into. The reword amends only if HEAD moved; an `exec` before the first `squash`/`fixup` fails if it did not, and keeps failing, so only `X` goes on.
- **Killed reword.** git forgets an `exec` line that is killed half-way (timeout, quit), so `C` would finish with the old message. The reword is listed twice; a marker file makes the second a no-op.
- `S` is refused while the rebase is stopped on an `exec`: git would only run it again.

## Ignored files
git overwrites ignored files without asking, and a rebase checks out older commits: a file the branch untracked (a committed `.env`) would be lost for good. The run is refused if an untracked file, ignored or not, sits at a path any commit of the range touches (`irebase_clobber.go`, added with M18).

## Messages
- `--reschedule-failed-exec`, so `C` retries a reword that a hook rejected.
- `-c commit.cleanup=strip` on the run, `--continue` and `--skip`, so no config can leave git's squash template in a message.
- git strips comment lines, which would eat lines like `#123 fix`. When any message in the range (or a new one) has a line starting with the configured comment prefix, or it is `auto`, the same three commands get `-c core.commentChar=` set to a character no message line starts with. The choice is saved with the rebase files.
- These overrides apply only to a rebase whose `orig-head` matches the saved one.

## Cost
- The stale check is "re-resolve, then run", not atomic (as in ADR 0006).
- Overwriting the todo drops the `update-ref` lines of `rebase.updateRefs`: other branches are left alone.
- An `exec` amend runs the user's commit hooks.
- Shell quoting assumes a POSIX shell (Git's bundled `sh` on Windows).
- Continuing such a rebase with the git CLI keeps the todo guards, but not the cleanup and comment-character overrides.
- No `edit`, no splitting, no rebasing merges, no choosing another base.
