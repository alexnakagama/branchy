Status: done 2026-12-07. Where this differs from [ADR 0014](../../decisions/0014-interactive-rebase.md) (todo guards, message cleanup), the ADR is right.

# M17: Interactive rebase of the current branch
**Goal:** `i` on the current branch opens a "clean up before push" view listing its commits since the base. Reorder, squash, fixup, reword and drop them, then run it as one `git rebase -i`.   **ADR:** `docs/decisions/0014-interactive-rebase.md` (written in task 1; builds on ADR 0006)

## Decisions
- **Range:** `merge-base(HEAD, DefaultBase)..HEAD`, like Compare. Refuse when there is no base, HEAD is the base, the range has merge commits (`rev-list --merges`), or it has more than 200 commits (same cap as cherry-pick).
- **Feeding the todo:** branchy writes the todo file, then runs `rebase -i --no-autostash --no-autosquash --end-of-options <merge-base>` with `GIT_SEQUENCE_EDITOR="cp '<todo>'"`; git appends the path. No helper subcommand in `cmd/branchy`. (Rejected: a `branchy --sequence-editor` mode, which needs argv dispatch and the binary's path.)
- **Reword:** a `pick <hash>` line followed by `exec git commit --amend --only --allow-empty -F '<msgfile>'`. Each reword gets its own file. (Rejected: `reword` with GIT_EDITOR, because there is only one editor for every reword.)
- **Squash:** a plain `squash` line. The `GIT_EDITOR=true` already set by `cleanEnv` accepts git's combined message.
- **Temp files** go in `$(git rev-parse --git-path branchy-rebase)/`, so the reword files survive a conflict stop and `C`. They are deleted when a scan finds no rebase in progress.
- **Guard (ADR 0006 rule 1):** the run gets `want{Head, MergeBase}` and the original hash list. It refuses if HEAD or the merge-base moved, or if the steps aren't a permutation of the scanned hashes. It then calls `preflight`, which refuses a dirty tree, detached or unborn HEAD, and an operation in progress.
- **Validation (pure function):** the first kept step can't be squash or fixup; dropping everything is refused; an unchanged plan reports "nothing to change" and doesn't run.
- **Keys:** the view takes its keys before the globals. The `f`, `p` and `r` letters would otherwise fetch, pull and refresh. Keys: `j`/`k` move, `J`/`K` move the commit, `p` pick, `s` squash, `f` fixup, `d` drop, `r` reword (commit modal from `components/editor.go`), `enter` run, `esc` back (discards the plan). `q`, `?` and `ctrl+c` still work.
- **Confirm:** destructive, default Cancel. It counts the commits rewritten from the first changed step onward, says how many of those are pushed (then "you will need a force push (F)", copied from `previewText`), and names Reflog `5`/`R` as the undo.
- **Conflicts** use the existing `C`/`S`/`X` and Status resolve keys unchanged.

## Assumptions
- ⚠ `rebase -i` with `GIT_SEQUENCE_EDITOR`, `--end-of-options` and `exec` works on git 2.30. Only 2.56 is available locally, as with the rest of the roadmap.
- ⚠ With `GIT_EDITOR=true`, a squash message is cleaned (the `#` lines stripped). A test covers it.
- Overwriting the todo drops any `update-ref` lines that `rebase.updateRefs` adds. That's acceptable: other branches are left alone.
- An `exec` amend runs the user's commit hooks, like a normal commit does.

## Touches
- `internal/git/irebase.go` + `irebase_test.go` (new), `internal/git/runner.go` (modify: extra env per call)
- `internal/ui/irebase.go` + `irebase_flow_test.go` (new), `internal/ui/app.go`, `msgs.go`, `keys.go`, `branches.go` (modify)
- `docs/decisions/0014-interactive-rebase.md` (new), `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md` (modify)

## Risks
- `rebase.missingCommitsCheck=error` or `rebase.abbreviateCommands` in user config: we always write full, explicit `drop` lines, and a test sets both.
- If a reword's `exec` fails (a hook rejects it), the rebase stops on that exec. `C` must retry it, so the banner text must not claim there are conflicts.
- `cp` and single-quote quoting assume a POSIX shell. On Windows, Git's bundled `sh` covers it. Paths containing `'` are escaped as `'\''`.
