# Architecture

> M0–M6 are implemented. The MVP scope in the roadmap is covered.

## Packages
- `cmd/branchy`: flags (`-C <dir>`), resolves the repo root (`git rev-parse --show-toplevel`), starts the `tea.Program` with a context cancelled on SIGINT/SIGTERM. Exits with a clear error outside a repo or in a bare repo.
- `internal/git`: the only place that runs git.
  - `runner.go`: runs `git -C <root> ...` with a scrubbed environment (`LC_ALL=C`, `GIT_TERMINAL_PROMPT=0`, `GIT_LITERAL_PATHSPECS=1`, `SSH_ASKPASS_REQUIRE=never`, no `GIT_DIR`/`GIT_WORK_TREE`/`*ASKPASS`). Every command runs with `-c core.fsmonitor=false` (a repo's config must not run commands on open) and in its own session (`proc_unix.go`), so nothing can prompt on the tty; cancellation sends SIGTERM to the process group so git can release `index.lock`, with SIGKILL after `WaitDelay`. Remote ops add `-c core.sshCommand=ssh -o BatchMode=yes` only when the user has no ssh command configured. Output is capped at 64 MiB. `RunAllow` accepts extra exit codes (`diff --no-index`).
  - `branches.go`, `log.go`, `status.go`: commands + parsers into plain structs (`Branch`, `Commit`, `Status`/`FileChange`), plus `FileDiff`, `Show`, `InProgress`.
  - `actions.go`: mutations (switch/create/rename/delete branch, merge, rebase, abort, stage/unstage/discard, commit/amend, fetch, pull `--ff-only`, push). Every user-supplied branch name goes through `ValidateBranchName`.
- `internal/ui`: Bubble Tea models.
  - `app.go`: root model; active view, layout, status bar, modals, the busy lock and refresh; routes messages.
  - `branches.go` (home), `status.go`, `log.go`: per-view state, rendering and keys. `list.go` is the shared filterable list, `detail.go` the right-hand viewport.
  - `components/`: confirm modal, one-line prompt, commit-message editor (styled through `Theme`).
  - `keys.go`, `styles.go`, `msgs.go`, `text.go` (sanitizing).

## Message flow
```
key press -> view returns tea.Cmd -> internal/git call (off the UI goroutine, with a timeout)
          -> branchesMsg / statusMsg / logMsg / detailMsg / opDoneMsg -> root Update
          -> after any mutation (success or failure): refresh (branches + status + log)
          -> on error: first lines of stderr shown in the status bar
```
- Refresh results carry a sequence number; results from an older refresh are dropped. Detail results carry a request key and are dropped if the selection moved on.
- One mutating op at a time: while `busy` is set, further mutating keys are refused (not queued). Fetch/pull/push show a spinner and the UI stays responsive.
- Quitting cancels the app context, which terminates running git processes (SIGTERM, then SIGKILL). A superseded detail load is cancelled when a new one starts.
- All text from git (paths, branch names, subjects, diffs, errors) is sanitized before display: control characters and bidi overrides become `?`.

## Views
| Key | View | Left pane | Right pane |
|---|---|---|---|
| 1 | Branches (home) | local then remote branches, ahead/behind, last commit | commits in `HEAD..branch`, else recent log |
| 2 | Status | staged / unstaged / untracked files | diff of selected file |
| 3 | Log | commits on HEAD | `git show --stat` + patch |

Merge/rebase conflicts are detected from status and shown as a banner; resolving them happens outside the app in the MVP.

## Planned: stash (M7)
Not implemented yet; see the M7 section of [roadmap.md](roadmap.md) and [ADR 0004](decisions/0004-stash-view.md). Expected shape: `internal/git/stash.go` (list/push/apply/pop/drop/show, stashes addressed by hash), `internal/ui/stash.go` (view 4: stash list, diff of the selected stash), a `stashMsg` produced by `refresh()`, and all mutations through `a.mutate`.
