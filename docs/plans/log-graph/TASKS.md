# Tasks: log graph
Status: not started

- [ ] 1. Add graph types and parsers with fixture tests
  - edit: `internal/git/graph.go` (new), `internal/git/graph_test.go` (new) | read: `internal/git/log.go:13-57`, `internal/git/branches.go:53-73`, `internal/git/log_test.go:10-30`
  - contract: `type RefKind int` (`RefHead`, `RefLocal`, `RefRemote`, `RefTag`); `type Ref struct{ Name string; Kind RefKind }` (short name, e.g. `main`, `origin/main`, `v1.0`); `type GraphRow struct{ Graph string; Commit git.Commit; Refs []Ref; IsCommit bool }`
  - contract: `parseGraph(out string) ([]GraphRow, error)`: a commit line needs exactly 6 fields ending in `\x1e`, otherwise it errors (truncated); trailing spaces are trimmed from `Graph`; empty input gives nil, nil
  - contract: `parseDecor(d string) []Ref`: `HEAD -> refs/heads/x` gives `{x, RefHead}`; a bare `HEAD` gives `{HEAD, RefHead}`; `refs/stash` and `refs/remotes/*/HEAD` are dropped
  - fixtures (inline, like `TestParseCommits`): linear history, merge with `|\` and `|/` connector rows, octopus/crossing `| |`, a decorated line with all kinds, a truncated record
  - done: `go test ./internal/git -run 'TestParseGraph|TestParseDecor'`
- [ ] 2. Add `ListGraph` and a temp-repo integration test
  - edit: `internal/git/graph.go`, `internal/git/graph_test.go` | read: `internal/git/log.go:29-41`, `internal/git/helpers_test.go:12-69`
  - contract: `func (r Runner) ListGraph(ctx context.Context, all bool, limit int) ([]GraphRow, error)`: args are `log --graph --color=never --decorate=full <fmt> -n <limit>` then `--all`, or `--end-of-options HEAD --`; limit <= 0 means 200, as in `ListCommits`
  - test: a repo with a merge, a tag and a remote branch (`addRemote`); check there's at least one graph-only row, the chip kinds, and that `all=false` leaves out a commit that exists only on another branch
  - done: `go test ./internal/git -run TestListGraph`

--- session cut: git -> ui ---

- [ ] 3. Feed graph rows into the Log view
  - edit: `internal/ui/msgs.go:39-44`, `internal/ui/load.go:60-70,145-158`, `internal/ui/log.go:13-44,75-86`
  - contract: `logMsg.rows []git.GraphRow` replaces `commits`; `logView` gets `rows []git.GraphRow` and `all bool`, and `set(rows)` uses ids `hash` or `graphMark+strconv.Itoa(i)`; `v.list.skip` works as in `branches.go:61`; `selected()` returns the commit row's `Commit`; load calls `ListGraph(c, a.lg.all, 500)`
  - done: `go build ./... && go test ./internal/ui -run 'TestReflog'`
- [ ] 4. Render lanes and ref chips (after: 3)
  - edit: `internal/ui/log.go:46-61`, `internal/ui/theme.go:126-215`, `internal/ui/log_test.go` (new) | read: `internal/ui/columns.go:14-80`, `internal/ui/branch_rows.go:47-82`, `internal/ui/harness_test.go:18-139`
  - contract: `laneStyle(i int) lipgloss.Style` cycles accent/green/yellow/cyan/red and returns plain when `monochrome`; `styleRefHead/Local/Remote/Tag` are set in `SetTheme`; a row is `graph │ short │ chips subject │ author │ date`, with the graph width `min(widest, max(12, w/3))` and `…` when cut
  - test: `TestLogGraphRows` starts the app on a repo with a merge, presses `3`, checks with mustContain for `|\` and the branch chip, and checks that `j` moves from the merge to the next commit and never stops on a connector row
  - done: `go test ./internal/ui -run TestLogGraph`
- [ ] 5. Add the `a` scope toggle and the Log help text
  - edit: `internal/ui/keys.go:89-91,117-158,240-253`, `internal/ui/log.go:88-93`, `internal/ui/log_test.go` | read: `internal/ui/load.go:11`
  - contract: `kStageAll` ("a") in Log flips `a.lg.all` and reruns the log load, keeping the selection by hash when it still exists; the pane title shows `Log · HEAD` or `Log · all`
  - test: `TestLogAllToggle`: a commit that exists only on another branch shows up after `a` and goes away after a second `a`
  - done: `go test ./internal/ui -run TestLogAllToggle`
- [ ] 6. Add `y` copy hash and `n` branch at commit
  - edit: `internal/ui/log.go`, `internal/ui/reflog.go:191-200`, `internal/ui/keys.go`, `internal/ui/log_test.go`
  - contract: new `kCopy` ("y"); `y` returns `tea.Batch(tea.SetClipboard(full hash), info "copied <short>")`; `func (a *App) branchAt(label, hash, initial string) tea.Cmd` is pulled out of `branchAtRow`, which then calls it; in Log, `n` calls `branchAt(short+" "+subject, hash, "")`
  - test: `TestLogCopyHash` (the info line contains `copied`) and `TestLogNewBranchAtCommit` (like `reflog_test.go:113-133`)
  - done: `go test ./internal/ui -run 'TestLogCopy|TestLogNewBranch|TestReflogNewBranchAtEntry'`
- [ ] 7. Add footer hints for Log
  - edit: `internal/ui/footer.go:91-104`
  - contract: the `viewLog` case is `{"enter","patch/stat"}, {"a","HEAD/all"}, {"y","copy hash"}, {"n","branch here"}`
  - done: `gofmt -l . && go vet ./... && go test ./...`

## Fresh session
- [ ] 8. Update the docs: `docs/keys.md:88-90` (Log keys, the OSC 52/tmux note, filtering hides connector rows), `docs/architecture.md` (lines 9, 41-44, 68: graph.go and the Log row), `docs/roadmap.md` M21 marked implemented, with its out-of-scope items (`K`, `v`, box glyphs)
  - done: every key in `keys.go` that Log handles is listed in `docs/keys.md`
- [ ] 9. Write `docs/decisions/0020-log-graph.md` from `git diff` + `PLAN.md`
  - done: records the shipped behavior and any deviations from `PLAN.md`
