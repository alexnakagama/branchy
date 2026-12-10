# Tasks: file history and blame
Status: not started

- [ ] 1. Git: file history listing and parser
  - edit: `internal/git/filelog.go` (new), `internal/git/filelog_test.go` (new) | read: `internal/git/log.go:13-60`, `internal/git/branches.go:53-75`, `internal/git/helpers_test.go:12-50`
  - contract: `type FileCommit struct { Commit; Path, OldPath, Status string }`; `func (r Runner) FileLog(ctx context.Context, path string, limit int) ([]FileCommit, error)`; `func parseFileLog(out string) ([]FileCommit, error)` — commit without name-status record inherits previous path; unborn repo → nil, nil
  - done: `go test ./internal/git -run 'TestParseFileLog|TestFileLog'` (fixtures: plain, rename, merge without record, unicode path; temp repo: rename followed, untracked path empty)
- [ ] 2. Git: one commit's diff of a file, and a commit's file list
  - edit: `internal/git/filelog.go`, `internal/git/filelog_test.go` | read: `internal/git/status.go:217-250`, `internal/git/log.go:153-175`, `internal/git/compare.go:177-225`
  - contract: `func (r Runner) FileDiffAt(ctx context.Context, c FileCommit) (string, error)` (hash checked with `hashRe`; `-m --first-parent`, prefixes as `FileDiff`); `func (r Runner) CommitFiles(ctx context.Context, hash string) ([]ChangedFile, error)` via `parseNameStatus` — root commit works
  - done: `go test ./internal/git -run 'TestFileDiffAt|TestCommitFiles'` (incl. renamed commit, root commit, merge commit, `diff.noprefix=true`)
- [ ] 3. Git: blame
  - edit: `internal/git/blame.go` (new), `internal/git/blame_test.go` (new) | read: `internal/git/runner.go:59-80`
  - contract: `type BlameLine struct { Hash, Author, Summary, OrigPath, Text string; Date time.Time; OrigLine, Line int; Boundary bool }`; `func (r Runner) Blame(ctx context.Context, rev, path string) ([]BlameLine, error)`; `func parseBlame(out string) ([]BlameLine, error)` — headers cached per hash; tab-prefixed content line; binary → `ErrBinaryBlame`
  - done: `go test ./internal/git -run 'TestParseBlame|TestBlame'` (fixtures: repeated hash, boundary, `previous`/`filename` lines, CRLF, empty file; temp repo: blame at an old rev, blame of `<hash>^` with old path)

--- session cut: git -> ui ---

- [ ] 4. UI plumbing: view, messages, keys, load and leave
  - edit: `internal/ui/filelog.go` (new), `internal/ui/app.go`, `internal/ui/msgs.go` | read: `internal/ui/compare.go:22-95,194-270`, `internal/ui/app.go:34-42,255-290`, `internal/ui/msgs.go:101-108`
  - contract: `viewFileLog` after `viewCompare`; `type fileLogView struct { list listModel; path string; commits []git.FileCommit; back viewID; seq int; loaded, loading, failed bool; blame blameState }`; `fileLogMsg{seq int; path string; commits []git.FileCommit; err error}`; `func (a *App) startFileLog(path string, back viewID) tea.Cmd`; leaving bumps `seq` (as `leaveCompare`); `kFileLog = L`, `kBlame = B`, `kBlameParent = ","` in `keys.go` with `case viewFileLog: return a.fileLogKey(msg)` in `handleKey` (keys.go:205-330); add `fileLogMsg`, `blameMsg` to `drain` (`internal/ui/harness_test.go:78`)
  - done: `go build ./... && go test ./internal/ui -run TestCompare`
- [ ] 5. History list and detail pane (after: 4)
  - edit: `internal/ui/filelog.go`, `internal/ui/detail_load.go` | read: `internal/ui/log.go:141-160,270-330`, `internal/ui/render.go:282-300`, `internal/ui/detail_load.go:70-112`
  - contract: rows = short hash, subject, dim author, age (`commitAge`), day separators (`dayBreaks`), a dim `renamed from <old>` on rename rows; `detailRequest` case `viewFileLog` with key `"filelog:"+hash+"\x00"+path`, loader `FileDiffAt`, `diff: true`; header title `history <path>`; empty state "No commits touch <path>."
  - done: `go test ./internal/ui -run TestFileLogShowsHistory`
- [ ] 6. Entry from Status and Compare (after: 5)
  - edit: `internal/ui/status.go`, `internal/ui/compare.go`, `internal/ui/filelog_test.go` | read: `internal/ui/status.go:44-60,169-180,361-380`, `internal/ui/compare.go:81-95,255-280`
  - contract: Status `L` uses `entry.name()` (any section; heading → no-op); Compare `L` uses `f.Path`; `esc` in file log returns to that view with its selection intact
  - done: `go test ./internal/ui -run 'TestFileLogFromStatus|TestFileLogFromCompare'`
- [ ] 7. Entry from Log via file picker (after: 5)
  - edit: `internal/ui/log.go`, `internal/ui/filelog.go`, `internal/ui/filelog_test.go` | read: `internal/ui/logactions.go:145-170`, `internal/ui/components/choice.go:12-60`
  - contract: `L` on a Log commit runs `CommitFiles` in a Cmd (`commitFilesMsg{seq, hash, files, err}`, also into `drain`), then `openChoice` (label = path, hint = status) unless exactly one file; the opened history selects that commit if listed; no files → "commit changes no files"
  - done: `go test ./internal/ui -run TestFileLogFromLog`
- [ ] 8. Blame mode: load and render (after: 5)
  - edit: `internal/ui/blame.go` (new), `internal/ui/filelog.go`, `internal/ui/filelog_test.go` | read: `internal/ui/syntax.go` (highlighter entry), `internal/ui/diffview.go:95-120`
  - contract: `type blameState struct { on bool; rev, path string; lines []git.BlameLine; rows []string; list listModel; seq int }`; `blameMsg{seq int; rev, path string; lines []git.BlameLine; rows []string; err error}` (rows pre-rendered in the Cmd); full-width pane, gutter = line number, then short hash · author · age on the first line of each same-commit run only; title `blame <path> @ <short>`; `B` toggles; binary → error line "binary file; no blame"
  - done: `go test ./internal/ui -run TestBlameShowsLines`
- [ ] 9. Blame navigation (after: 8)
  - edit: `internal/ui/blame.go`, `internal/ui/filelog_test.go`
  - contract: `enter` → history mode, select that line's commit (not in list → "commit not in the last 500 of this file"); `,` → blame `<hash>^` at `OrigPath`, keeping the cursor on `OrigLine` clamped; boundary/root line → "no older version"; `esc` → history mode, second `esc` → `back`
  - done: `go test ./internal/ui -run 'TestBlameJump|TestBlameParent'`
- [ ] 10. Palette, footer and help (after: 9)
  - edit: `internal/ui/palette_actions.go`, `internal/ui/footer.go`, `internal/ui/help.go` | read: `internal/ui/palette_actions.go:16-30,116-145`
  - contract: palette "File history" in Status/Compare/Log (avail: a file/commit selected); in `viewFileLog`: "Blame file", "Blame parent", "Back"; footer hints per mode
  - done: `go test ./internal/ui -run 'Palette|FileLog|Blame'`

## Fresh session
- [ ] 11. Update `docs/keys.md` (File history + Blame sections), `docs/architecture.md` (view, msgs, git files), `docs/conventions.md` (blame porcelain parsing), `docs/roadmap.md` (M40, move this plan to `docs/plans/archive/file-history.md`)
  - done: `gofmt -l . && go vet ./... && go test ./...` green; docs match keys in `internal/ui/keys.go`
- [ ] 12. Write `docs/decisions/0035-file-history.md` from `git diff` + `PLAN.md`, then run the code reviewer and fix findings
  - done: ADR records shipped behavior and deviations; verify command green
