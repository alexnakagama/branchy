Status: done 2026-12-08

# Auto-refresh
**Goal:** branchy notices outside changes (editor saves, git in another terminal) without `r`.   **ADR:** to write (task 8)

## Decisions
- Refresh on `tea.FocusMsg` (`View.ReportFocus = true`). Bubble Tea v2.1.2 has `FocusMsg`/`BlurMsg` in focus.go.
- A 2s `tea.Tick` stats .git files (no subprocess) and runs the existing `refresh()` only when the stamp changes. It keeps running while blurred because it's cheap.
- While focused and in Status, also run `git status` every 5s and compare it with `a.repo`. Stamps also cover the mtime and size of the files Status lists, so editing a file that's already modified is caught.
- Stamp baseline: the refresh's status Cmd stats *before* it runs git and ships the stamp in `statusMsg`. A change during a refresh then triggers one more refresh, and none is lost.
- Read-only status calls run with `GIT_OPTIONAL_LOCKS=0`, so our own `git status` doesn't rewrite `.git/index` and set off the poll again (feedback loop).
- Gate `quiet()`: no modal, not busy, no `?` help, not in `viewRebase`. While gated, the baseline isn't updated, so the first tick after the gate clears catches up. No pending flag.
- `BRANCHY_AUTOREFRESH=off` disables it; on by default. Read in main.go like `BRANCHY_SYNTAX`.
- Rejected: fsnotify, because it adds a dependency, has per-OS quirks and floods events on recursive working-tree watches.

## Assumptions
- Selection survives refresh by ID (list.go:42-53), and so does the filter. ⚠ Check that `listModel.set` keeps `filter`/`idx`.
- ⚠ A refresh that leaves the selection unchanged doesn't reset the detail pane's scroll. If it does, keep the scroll when the detail key is unchanged.
- Per-worktree paths come from `rev-parse --git-dir`; refs and packed-refs come from `--git-common-dir` (worktree.go:281-295 `gitPath`).
- Terminals without focus reporting never send FocusMsg, so start with `focused = true`.

## Touches
- `internal/git/watch.go` (new), `internal/git/watch_test.go` (new), `internal/git/status.go` (modify)
- `internal/ui/autorefresh.go` (new), `internal/ui/autorefresh_test.go` (new), `internal/ui/msgs.go`, `internal/ui/load.go`, `internal/ui/app.go`, `internal/ui/render.go`, `internal/ui/harness_test.go`
- `cmd/branchy/main.go`; docs: `keys.md`, `architecture.md`, `roadmap.md`, `conventions.md`, new ADR

## Risks
- Tests: `runWithTimeout` waits 600ms on a 2s tick, so every test slows down. Disable via a package var in a new `TestMain`, and enable it only in autorefresh tests.
- Ref updates replace files by rename, so only the parent dir's mtime changes. Walk the dirs under `refs/` (dirs only, not files). That's slow with many nested remote refs, so cap the walk and treat overflow as "changed".
- A write between `git status` and the stat of a listed file goes undetected until the next change (narrow window, accepted).
- Coarse mtime on some filesystems (1s or 2s) can miss two writes in the same second. Size is part of the stamp to reduce this.
