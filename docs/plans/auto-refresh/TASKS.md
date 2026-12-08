# Tasks: Auto-refresh
Status: not started

- [ ] 1. Add the stat-only watcher to the git layer
  - edit: `internal/git/watch.go` (new), `internal/git/watch_test.go` (new) | read: `internal/git/worktree.go:216-300` (`sameDir`, `commonDir`, `gitPath`), `internal/git/status.go:159-200` (InProgress names)
  - contract: `type Stamp string`; `func (r Runner) WatchPaths(ctx context.Context) ([]string, error)`. Per-worktree (`--git-dir`): HEAD, index, logs/HEAD, FETCH_HEAD, MERGE_HEAD, CHERRY_PICK_HEAD, REVERT_HEAD, rebase-merge, rebase-apply, sequencer. Common (`--git-common-dir`): packed-refs, refs. `func Fingerprint(paths []string, root string, files []string) Stamp`: mtime+size per path, missing paths count as "absent", dirs under `refs` walked (cap 2000 dirs, then a fixed "overflow" token), `files` resolved relative to `root`. No git process.
  - done: `go test ./internal/git -run 'TestFingerprint|TestWatchPaths'` (equal with no change; differs after commit, branch create, `update-ref` on a nested ref, file edit in `files`; linked worktree: HEAD comes from its own git dir)

- [ ] 2. Make read-only status calls lock-free
  - edit: `internal/git/status.go:62-69` (`Status`, via `runEnv` at runner.go:85) | read: `internal/git/runner.go:68-105`
  - contract: `Status` passes `GIT_OPTIONAL_LOCKS=0`; no signature change
  - done: `go test ./internal/git -run TestFingerprintStableAcrossStatus` (touch a tracked file, take the stamp, call `Status`, stamp unchanged)

--- session cut: git -> ui ---

- [ ] 3. Add the messages and state
  - edit: `internal/ui/msgs.go` (after 29-36), `internal/ui/app.go:40-76`
  - contract: `statusMsg` gets `stamp git.Stamp; watch []string`. New `autoTickMsg{gen int}`, `pollMsg{seq int; stamp git.Stamp; status *git.Status; err error}`. App gets `watch []string; stamp git.Stamp; focused bool; tickGen int; lastStatusPoll time.Time` (`focused` starts true in `NewWithContext`)
  - done: `go build ./...`

- [ ] 4. Stamp inside refresh
  - edit: `internal/ui/load.go:34-155` (status Cmd in `refresh`, `onStatus`)
  - contract: the status Cmd resolves `WatchPaths` only when `a.watch` is nil (passed in by value), takes `Fingerprint(watch, root, prevFiles)` *before* `Status`, and fills `statusMsg.stamp/watch`. `onStatus` stores both when `m.seq == a.seq`. `prevFiles` is the paths of `a.st.entries` (status.go:60), read in `refresh`, not in the Cmd.
  - done: `go test ./internal/ui -run TestStaleResultsAreDropped`

- [ ] 5. Poll loop, gate and focus
  - edit: `internal/ui/autorefresh.go` (new), `internal/ui/app.go:97,113-177` (Init, update switch), `internal/ui/render.go:52-65`
  - contract: `var autoRefresh = true`; `func SetAutoRefresh(v string)` ("off" turns it off, like `SetSyntax` styles.go:72); `func (a *App) quiet() bool` (modal==nil && busy=="" && !help && view!=viewRebase && !rb.running); `func (a *App) tick() tea.Cmd` (tea.Tick 2s, carries `++a.tickGen`). `onAutoTick` drops a stale gen and reschedules; when `quiet()` it issues a poll Cmd: Fingerprint, plus `Status` if focused && view==viewStatus && 5s since `lastStatusPoll`. `onPoll` drops `seq != a.seq`; if the stamp differs from `a.stamp`, or `status` differs from `a.repo` (`reflect.DeepEqual`), it returns `a.refresh()`. FocusMsg: `focused=true`, `a.refresh()` if `quiet()`. BlurMsg: `focused=false`. `Init` = `tea.Batch(a.refresh(), a.tick())` when `autoRefresh`. `View` sets `v.ReportFocus = autoRefresh`.
  - done: `go build ./... && go test ./internal/ui -run TestStaleResultsAreDropped`

- [ ] 6. Keep the existing tests fast
  - edit: `internal/ui/harness_test.go` (add `TestMain` that sets `autoRefresh = false`)
  - done: `go test ./internal/ui` (runtime about the same as before)

- [ ] 7. Auto-refresh flow tests, then the env flag
  - edit: `internal/ui/autorefresh_test.go` (new), `cmd/branchy/main.go:47-49` | read: `internal/ui/harness_test.go:42-112`, `internal/ui/flow_test.go:177-195`
  - contract: tests call `onAutoTick`/`onPoll` directly (no real ticks). Cover: an outside `gitIn` commit leads to `seq+1` and the new branch row on `screen`; no change leaves `seq` alone; with a modal open nothing happens, then after close the next tick refreshes; a FocusMsg refreshes; in Status, editing an already-modified file shows the new diff; a stale `tickGen` is dropped. main.go: `ui.SetAutoRefresh(os.Getenv("BRANCHY_AUTOREFRESH"))`.
  - done: `go test ./internal/ui -run TestAutoRefresh && go build ./cmd/branchy`

## Fresh session
- [ ] 8. Docs: env line in `docs/keys.md` (next to BRANCHY_SYNTAX, lines 7-9), the poll/focus flow in `docs/architecture.md` (near the refresh sequence at ~56-59), M26 in `docs/roadmap.md` (out of scope: fsnotify, watching untracked dirs recursively, configurable interval), the `GIT_OPTIONAL_LOCKS=0` rule in `docs/conventions.md`; write `docs/decisions/0021-auto-refresh.md` from `git diff` + `PLAN.md`
  - done: `gofmt -l . && go vet ./... && go test ./...`; the ADR records shipped behavior and deviations from `PLAN.md`
