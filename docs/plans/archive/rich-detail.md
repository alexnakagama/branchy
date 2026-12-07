Status: done 2026-12-07

# Rich detail panes (M20, visual polish phase 3)
**Goal:** Make the right-hand pane readable at a glance. Every diff gets a line-number gutter, tinted added and removed lines, highlights on the changed words, and one header bar per file. Commits and branches get a structured header. The Log graph column gets its own plan (M21).   **ADR:** none. This changes display only; the one git change adds a read-only query.

## Decisions
- New renderer `internal/ui/diffview.go`: `renderDiff(text string, width int) (rows []string, rowOf []int)`. It replaces `colorizeDiff` (`styles.go:104`) everywhere `detailResult.diff` is true. `rowOf` maps a source line index to its rendered row, so `Hunk.Start` still works after the header lines are collapsed.
- **Load and render are separate steps.** The loader (git plus `sanitizeBlock`/`capLines`) runs once. The App caches the raw `detailResult`, and a separate render Cmd turns it into rows for the current pane width. A `WindowSizeMsg` (`app.go:113`) starts only a re-render, with no git call. The old rows stay on screen until the new ones arrive (no "loading…"). A render result whose key or width is stale is dropped, using the same `gen` guard as `detailMsg` (`msgs.go:76`).
- Gutter: two columns for old and new line numbers taken from the `@@` counters. It shows both columns from 80 columns up, only the new column from 50, and none below that. Width buckets live in one `gutterMode(width)` helper.
- Tints: a subtle background on `+` and `-` lines, padded to the pane width, and a stronger background on the changed words. Colors are `colAddBg`, `colDelBg`, `colAddWordBg`, `colDelWordBg` and `colGutter` in `styles.go`; views never hardcode them.
- Intraline highlights are computed in Go (user's choice). The i-th line of a `-` run is paired with the i-th line of the `+` run right after it. Lines are tokenized into words, punctuation and spaces, then compared by LCS on the tokens. Highlights are skipped when a line has more than 200 tokens or more than 60% of its tokens changed, since that would look like noise.
- File header bar: the `diff --git`, `index`, `---`, `+++`, mode, rename and `Binary` lines collapse into one row, for example `M  internal/ui/app.go  +12 −3`, `R  old → new` or `A  path  bin`. The status letters and icons are the ones the Compare rows use. The `+N −M` counts come from a first pass over each file.
- Hunk mode: `detail.paint` (`detail.go:88`) and `scrollTo` (`detail.go:110`) translate source indexes through `rowOf`. The `▌` mark goes left of the line-number gutter.
- Commit header: a new `git.CommitInfo(ctx, hash)` reads one `log -1 --format=` record split on `%x1f` (hash, parents, author name and email, author date, committer, commit date, `%D` refs, body). `Show` (`git/log.go:63`) gets a `--format=` option that leaves out the `fuller` header, so the stat and patch come after a header block drawn by the UI. It is used by `logDetail`, `reflogDetail` and `rebaseDetail`.
- Branch header: `branchDetail` (`branches.go:105`) draws its summary with a shared `kvBlock` helper (dim keys, aligned values, refs as colored labels) instead of plain text. `worktreeDetail` and `stashDetail` reuse `kvBlock`.

## Assumptions
- ⚠ Lip Gloss v2 and Bubble Tea v2 downsample the tint colors to the terminal's profile (256 or 16 colors). A 16-color terminal might lose the backgrounds; then only the text colors are left, and that is acceptable.
- Combined diffs (`diff --cc`, `@@@` headers from `show` on a merge) pass through as colored text, without a gutter or intraline highlights.
- A diff that is not in git's unified format (the stat block, a stash's untracked-files header) passes through, colored as now.
- `maxDetailLines` (`text.go:11`) still caps the source lines. The display cap for hunk navigation stays in source indexes.

## Touches
- `internal/ui/diffview.go`, `diffview_test.go`, `kv.go` (new)
- `internal/ui/detail.go`, `msgs.go`, `app.go`, `styles.go`, `hunks.go`, `branches.go`, `log.go`, `reflog.go`, `irebase.go`, `stash.go`, `worktrees.go` (modify)
- `internal/git/log.go`, `log_test.go` (`CommitInfo`, `parseCommitInfo`, `Show` format option)
- Tests: `text_test.go` (the colorizeDiff tests move to `diffview_test.go`), `hunks_test.go`, `render_test.go`
- Docs: `docs/conventions.md` (## UI, ## Hunks), `docs/architecture.md` (## Hunk staging: the loader/render split), `docs/roadmap.md` (M20)

## Risks
- The `rowOf` mapping is the riskiest part. If it is off by one, hunk mode stages one hunk while marking another. `hunks_test.go` must check that the marked rows are exactly that hunk's rows when there is a collapsed header above it.
- Re-rendering 5000 lines with LCS on every resize could be slow. Bench `renderDiff` on a 5000-line fixture and debounce resizes if one render takes more than ~30 ms.
- Padding tints to the full width depends on `ansi.StringWidth` of sanitized text. Wide runes or leftover tabs could misalign rows, so expand tabs before measuring.
- Callers or tests that read `Show`'s `fuller` text will break when the header moves to `CommitInfo`. Grep for `Show(` before changing it.

## Deviations and results
- Task 2: the differ is in `worddiff.go` (file size); the 60% limit counts non-space tokens.
- Task 3: header parsing is in `diffhead.go`; the bar also notes mode changes, symlinks, submodules.
- Task 6: fields are NUL-terminated (`docs/conventions.md`), not `%x1f`; `%N` kept so notes still show; `Show` always omits the header. `Show` and `StashShow` pin `a/` `b/`.
- Task 10: `renderDiff`, 5000 lines at width 120: 10 ms for code, 47 ms worst case (~200 tokens a line). Added a 50 ms resize debounce.
- Review: no critical, high or medium findings; the five low ones were fixed, plus U+061C in `isBidi`. Commit dates use `--date=raw` to keep the recorded zone. `detail.go` and `diffview.go` were split (`detail_load.go`, `diffrows.go`).
- Filling the viewport with a diff at the cap takes about 11 ms in `Update`.
