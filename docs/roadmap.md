# Roadmap

Status: M0–M6 are implemented. Remaining TODO(verify): the minimum git version has been tested only on git 2.56.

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

## Out of scope for the MVP
Conflict resolution UI, interactive rebase, stash, worktree management, submodules, hunk-level staging.

## Environment assumptions
- Minimum git 2.30 (`switch`, `--end-of-options`, `--porcelain=v2`). TODO(verify): only exercised on git 2.56 so far.
- Bare repos: exit with a clear error. Linked worktrees: work normally, since `-C <root>` handles them.
- Terminal under 60x15: show a "terminal too small" message instead of rendering panes.
