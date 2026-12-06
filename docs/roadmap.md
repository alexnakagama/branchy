# Roadmap

Status: M0–M7 are implemented. Remaining TODO(verify): the minimum git version has been tested only on git 2.56.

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

## Out of scope for the MVP
Conflict resolution UI, interactive rebase, worktree management, submodules, hunk-level staging. (Stash moved to M7.)

## Environment assumptions
- Minimum git 2.30 (`switch`, `--end-of-options`, `--porcelain=v2`). TODO(verify): only exercised on git 2.56 so far.
- Bare repos: exit with a clear error. Linked worktrees: work normally, since `-C <root>` handles them.
- Terminal under 60x15: show a "terminal too small" message instead of rendering panes.
