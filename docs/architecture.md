# Architecture

> M0 is implemented (`cmd/branchy`, `internal/git/runner.go`, `internal/ui/app.go`); the rest is planned. Items marked TODO(verify) must be checked once implemented.

## Packages
- `cmd/branchy`: flags (`-C <dir>`), resolves the repo root (`git rev-parse --show-toplevel`), starts the `tea.Program`. Exits with a clear error outside a repo.
- `internal/git`: the only place that runs git.
  - `runner.go`: runs `git -C <root> ...` with `LC_ALL=C`, `GIT_TERMINAL_PROMPT=0`; returns stdout, stderr, error.
  - `status.go`, `branches.go`, `log.go`, `diff.go`: commands + parsers into plain structs (`FileChange`, `Branch`, `Commit`).
  - `actions.go`: mutations (stage, commit, checkout, branch create/delete/rename, merge, rebase, fetch, pull, push).
- `internal/ui`: Bubble Tea models.
  - `app.go`: root model; active view, window size, status bar, error line; routes messages.
  - `branches.go` (home), `status.go`, `log.go`: one model per view, each with a list pane and a detail pane.
  - `components/`: diff viewport, one-line prompt, confirm modal, commit-message modal.
  - `keys.go`, `styles.go`, `msgs.go`.

## Message flow
```
key press -> view Update returns tea.Cmd -> internal/git call (off the UI goroutine)
          -> gitDoneMsg{op, output, err} -> root Update
          -> on success after a mutation: refresh (status + branches + log)
          -> on error: stderr shown in the status bar
```
Remote ops (fetch/pull/push) show a spinner and don't block input. TODO(verify): concurrency rule for overlapping ops (planned: one mutating op at a time).

## Views
| Key | View | Left pane | Right pane |
|---|---|---|---|
| 1 | Branches (home) | local then remote branches, ahead/behind, last commit | commits in `HEAD..branch`, else recent log |
| 2 | Status | staged / unstaged / untracked files | diff of selected file |
| 3 | Log | commits on HEAD | `git show --stat` + patch |

Merge/rebase conflicts are detected from status and shown as a banner; resolving them happens outside the app in the MVP.
