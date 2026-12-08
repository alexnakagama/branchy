# Tasks: Committed, not pushed
Status: not started

- [ ] 1. Split `Compare` so the merge-base→files half can be reused
  - edit: `internal/git/compare.go` | read: `internal/git/compare.go:36-135`
  - contract: `func (r Runner) compareHashes(ctx context.Context, c *Comparison) error`, which needs `c.BaseHash`/`c.TipHash` set and fills MergeBase, Ahead/Behind, Files, totals and the cap (lines 78-133). `Compare` keeps its ref checks, resolves, then calls it. Behavior doesn't change.
  - done: `go test ./internal/git -run 'TestCompare|TestParseNameStatus|TestParseNumstat|TestJoinChanges'`

- [ ] 2. Add `Unpushed`: the files of HEAD's commits that aren't on the upstream (or base)
  - edit: `internal/git/unpushed.go` (new), `internal/git/unpushed_test.go` (new) | read: `internal/git/integrate.go:43-51,124-138`, `internal/git/base.go:11-14,37-58`, `internal/git/helpers_test.go:12-67`, `internal/git/push_test.go:85-`
  - contract: `type Unpushed struct { Comparison; ViaUpstream bool }`; `func (r Runner) Unpushed(ctx context.Context) (Unpushed, error)`. The base is `rev-parse --symbolic-full-name --verify --quiet @{upstream}` (RunAllow exit 1 = none). When that's empty, use `DefaultBase`; `ErrNoBase` returns a zero value and nil. If HEAD is unborn (resolveCommit fails on `HEAD`), return a zero value and nil. Target is `"HEAD"`, and `TipHash` is pinned. A HEAD equal to the base gives no Files.
  - done: `go test ./internal/git -run TestUnpushed`. Cases: commit after push is listed; a remote-only commit is not; no upstream falls back to main with `ViaUpstream=false`; no base and unborn both give zero values; a rename shows `OldPath`.

--- session cut: git -> ui ---

- [ ] 3. Load it with Status
  - edit: `internal/ui/msgs.go`, `internal/ui/load.go` | read: `internal/ui/msgs.go:28-35`, `internal/ui/load.go:41-49,103-128`
  - contract: `statusMsg.unpushed git.Unpushed`. It's filled after `InProgress` only when `!(st.Upstream != "" && st.UpstreamCounted && st.Ahead == 0)`, and its error is dropped (zero value). `onStatus` calls `a.st.set(m.status, m.unpushed)`.
  - done: `go build ./... && go vet ./internal/ui`

- [ ] 4. Add the `secCommitted` rows to the status list
  - edit: `internal/ui/status.go` | read: `internal/ui/status.go:14-130`, `internal/ui/compare.go:120-145` (`fileCounts`, `statusStyled`)
  - contract: `secCommitted` after `secUntracked`. `entry` gains `change git.ChangedFile`. `statusView` gains `up git.Unpushed`. `set(st git.Status, up git.Unpushed)` appends one entry per `up.Files`. `tag()` gives `"unpushed"`/`styleDim`. `code()` gives `change.Status`, and `path()` gives OldPath → Path. Add a 4th column (`fileCounts`, empty for other sections).
  - done: `go test ./internal/ui -run TestStatus` (and update any `set(` callers in tests)

- [ ] 5. Make the section read-only and give it its diff
  - edit: `internal/ui/status.go`, `internal/ui/hunks.go`, `internal/ui/footer.go` | read: `internal/ui/status.go:132-217`, `internal/ui/hunks.go:103-121`, `internal/ui/footer.go:99-111`
  - contract: `statusDetail` handles `secCommitted` with key `"committed:"+MergeBase+":"+TipHash+":"+OldPath+"\x00"+Path`, loader `g.CompareDiff(ctx, up.Comparison, e.change)`, no `ParsePatch`, and title naming `shortRef(base)..HEAD`. `statusKey`: on a committed row, `space`/`x`/`O`/`T`/`e` set the footer message "already committed; P pushes it". `c`/`A`/`M`/`a`/`s` still work. `hunkTarget` refuses it. `statusHints` for it is `{"P","push"},{"c","commit"},{"A","amend"},{"s","stash"}`.
  - done: `go vet ./internal/ui`

- [ ] 6. Flow tests
  - edit: `internal/ui/unpushed_test.go` (new) | read: `internal/ui/remote_test.go:15-50,177-200`, `internal/ui/harness_test.go:18-160`, `internal/ui/compare_test.go:12-40`
  - contract: on a `tracked` repo, commit a file, then `2` shows `unpushed` with the path and `+N`. Selecting it shows the diff. `space` leaves the repo unchanged and shows the message. `tab` refuses. After `P` the section is gone. With no upstream (testRepo on `feature`), the rows are vs main and the title says so. A working tree that's otherwise clean still lists the rows.
  - done: `go test ./internal/ui -run TestUnpushed`

## Fresh session
- [ ] 7. Update the docs and write the ADR
  - edit: `docs/keys.md:50-65` (Status: section, read-only, keys refused), `docs/architecture.md:9,67` (git file list, views row), `docs/decisions/0017-unpushed-section.md`
  - done: `gofmt -l . && go vet ./... && go test ./...` is clean, and the ADR records the shipped behavior and any deviations from `PLAN.md`
