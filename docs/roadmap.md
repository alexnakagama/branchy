# Roadmap

Status: M0–M8 are implemented. Remaining TODO(verify): the minimum git version has been tested only on git 2.56.

Each milestone ends green on `gofmt -l . && go vet ./... && go test ./...`.

## M0: Scaffold
`go.mod` (Go 1.27, module `github.com/alexnakagama/branchy`, Charm v2 per ADR 0003), `cmd/branchy` with `-C`, repo-root detection, empty root model that quits on `q`.

## M1: Branches view (home)
- `internal/git/runner.go` (+ tests against a temp repo).
- `branches.go`: `for-each-ref` parser (name, short hash, upstream, ahead/behind via `%(upstream:track)`, date, subject, HEAD marker), fixture tests.
- `log.go`: `HEAD..branch` listing.
- UI: list + detail panes, navigation keys, error line.

## M2: Branch actions
Checkout, create, rename, delete, with the confirm modal and one-prompt component. Integration tests per action.

## M3: Status and staging
`status --porcelain=v2 -z --branch` parser, diff viewport, stage/unstage/discard, conflict banner.

## M4: Commit
Commit-message modal, `git commit -F -`, amend.

## M5: Log view
Commit list, `git show` detail.

## M6: Remote ops and merge/rebase
Fetch/pull/push with spinner, one mutating op at a time, merge/rebase with confirm.

## M7: Stash (implemented, see [ADR 0004](decisions/0004-stash-view.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first.

1. **Git layer, `internal/git/stash.go`.**
   - `Stash{Hash, Short, Branch, Message, Date}` from `stash list --format=%H%x00%h%x00%at%x00%gs%x00`, parsed with `splitFields` by `parseStashes`. The subject forms are `On <branch>: <msg>` and `WIP on <branch>: <sha> <subject>`, including `(no branch)`.
   - `ListStashes`, `StashPush(ctx, message)` (`-u`, message via `-m`), `StashApply`, `StashPop` (both `--index`), `StashDrop`, `StashShow(ctx, hash)`.
   - Hash validated with `hashRe` and matched exactly against the full stash hashes; apply/pop run on the commit hash itself and drop resolves the index right before use (ADR 0004 rule 1). `stash` subcommands get no `--end-of-options` (support in git 2.30 is unverified); a validated hex string can't be an option.
   - `StashPush` runs with `GIT_LITERAL_PATHSPECS` off: with it on, `stash -u` keeps the untracked files in the work tree.
   - Message: single line, no control characters, at most 200 chars; it is the value of `-m`, so a leading `-` is safe.
   - "Nothing to stash" is detected by comparing `refs/stash` before and after the push, not by matching git's English output.
   - Unborn repo: error "stash needs at least one commit".
   - Tests: parser fixtures (empty, both subject forms, detached, unicode); integration tests for push/list/apply/pop/drop, untracked files, nothing to stash, a pop conflict that keeps the stash, a stale hash that is refused, and a message starting with `-`.
2. **UI plumbing.** `stashMsg{seq, stashes, err}`, a fourth command in `refresh()` carrying the same `seq`, `viewStash`, key `4`.
3. **Stash view, `internal/ui/stash.go`.** Modelled on `log.go`: shared `listModel` on the left, `stashDetail()` feeding `syncDetail` on the right. All text goes through `sanitize`. Empty state "No stashes."
4. **Actions and keys.** In the stash view, `enter` applies, `o` pops, `d` drops (confirm, default focus Cancel). `s` (Status and Stash views) opens the one-line prompt for an optional message, then stashes. Everything goes through `a.mutate`. The header shows the stash count.
5. **Stash and switch.** When a branch switch fails and the already-loaded status is dirty, offer a confirm "Stash changes and switch?". It runs push then switch as one `mutate`. If the switch still fails the stash stays and the message says so; it never auto-pops. Do not detect "dirty" by matching git's error text.
6. **Tests and docs.** UI flow tests (key `4`, `s` prompt, drop defaults to Cancel, second mutation refused while busy, a conflicted pop shows the conflict banner). Update `keys.md`, `architecture.md`, `conventions.md`, move this section's status to implemented, then run the code reviewer and fix its findings.

Out of scope for M7: `stash branch`, stashing selected paths, `--keep-index`, renaming a stash.

## M8: Hunk staging (implemented, see [ADR 0005](decisions/0005-hunk-staging.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first.

1. **Git layer, `internal/git/hunks.go`.**
   - `Patch{Header []string, Hunks []Hunk, Plain bool}` and `Hunk{OldStart, OldLines, NewStart, NewLines int, Lines []string, Start int}`. `Start` is the hunk's line index in the diff text.
   - `ParsePatch(diff)` reads one file's unified diff:
     - `\ No newline at end of file` stays attached to its hunk.
     - An empty line inside a hunk is a blank context line.
     - `Plain` is false for binary, new, deleted, rename, copy and mode-only headers.
   - `Patch.One(i)` returns the header plus hunk `i`, newline-terminated.
   - `StageHunk`, `UnstageHunk`, `DiscardHunk(ctx, p, i)` run `apply [--cached] [--reverse] --whitespace=nowarn -` with `One(i)` on stdin. They refuse non-plain patches and an out-of-range `i`.
   - `StageHunk` first runs `apply --reverse --check` against the work tree: `apply --cached` only looks at the index, so without it a hunk edited away in the work tree since the diff was read would still be staged.
   - Hunk lines are cut by the counts in the `@@` header, not by prefix, so a content line like `--- x` or `diff --git` can't end a hunk. `Patch.Reason` says why a patch is not plain; `index` lines for symlinks (120000) and submodules (160000) are not plain either.
   - `FileDiff` gets `-U3 --src-prefix=a/ --dst-prefix=b/ --no-relative` (ADR 0005 rule 3).
   - Tests:
     - Parser fixtures: one hunk, several hunks, the no-newline marker, a blank context line, CRLF, a quoted or unicode path, and each non-plain header.
     - Integration tests: staging hunk 2 of 3 leaves hunks 1 and 3 unstaged; unstage and discard one hunk; a stale patch is refused after the file is edited and the index is unchanged; it still works with `diff.noprefix=true` and `diff.context=0` set; a non-plain patch is refused.
2. **UI plumbing.**
   - `detailLoader` returns `detailResult{text, diff, patch *git.Patch}`, and `detailMsg` carries the patch. Parsing happens in the Cmd.
   - `App` keeps the patch, `hunkSel` and `hunkFile` (section + path, without the status letters, so staging one hunk keeps the selection). `hunkSel` resets when another file or section is selected and is clamped otherwise, so the next hunk takes the selected one's place.
   - `App.patch` is nil while a diff loads and after any mutation, so a hunk action only ever uses the diff that is on screen.
3. **Hunk mode in the Status diff pane** (reached with `tab`).
   - `n`/`N` move to the next or previous hunk and scroll to it; `j`/`k` still scroll.
   - `space` stages the hunk, or unstages it in the staged section.
   - `x` discards it, unstaged only. The confirm reads "Discard hunk 2/5 of <path>?" and defaults to Cancel.
   - The selected hunk gets a `▌` gutter and the pane title shows "hunk 2/5". Lines are pre-split in the loader, so Update only moves the gutter.
   - Everything goes through `a.mutate`. Refusals (ADR 0005 rule 4) set the error line.
4. **Tests and docs.**
   - UI flow tests: `n` moves the selection and updates the title; `space` stages and the selection survives the refresh; `x` defaults to Cancel; a second mutation is refused while busy; an untracked file is refused.
   - Update `keys.md`, `architecture.md` and `conventions.md`, and mark this section implemented. Then run the code reviewer and fix its findings.

Out of scope for M8: splitting hunks, line-level selection, hunks for untracked files, editing a patch.

## Out of scope for the MVP
Conflict resolution UI, interactive rebase, worktree management, submodules. (Stash moved to M7, hunk-level staging to M8.)

## Environment assumptions
- Minimum git 2.30 (`switch`, `--end-of-options`, `--porcelain=v2`). TODO(verify): only exercised on git 2.56 so far.
- Bare repos: exit with a clear error. Linked worktrees: work normally, since `-C <root>` handles them.
- Terminal under 60x15: show a "terminal too small" message instead of rendering panes.
