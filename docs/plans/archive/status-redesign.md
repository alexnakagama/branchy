Status: done 2026-12-09

# Status view redesign
**Goal:** Bring Status up to the M30/M31 look: section headings with counts instead of a per-row tag column, `+N −N` on tracked rows, file-type icons, and a summary card above the list.   **ADR:** write `docs/decisions/0028-status-redesign.md` at the end

## Decisions
- Headings are list rows marked with `skip` (ids prefixed `headingMark`), the same way Branches does it (`internal/ui/branches.go:42-65`). The list already selects past headings, filtering hides them, and clicks on them do nothing.
- The tag column is dropped; each row is code · icon+path · counts. Conflicted rows keep the two-letter code in `styleErr`.
- The summary card works like `compareView.header()`: lines drawn above the list, list height reduced in `render.go:55`, and a mouse offset added in `mouse.go:162-166`. It is not part of the list, so filtering and the cursor never see it.
- Card content: branch + `trackPills` + upstream, then "ready to commit: N files +X −Y" (from staged counts) and "N changed · N untracked". No card when the list is empty; the empty state stays as it is.
- Counts come from a new `Runner.LineCounts`: `diff --cached --numstat -z` and `diff --numstat -z`, both `--no-renames --ignore-submodules=none`, keyed by path. `--no-renames` matches `Status` (which already passes it); `compareFlags` carries `-M`, so it is not reused as-is.
- Counts are optional, like the unpushed section: if reading them fails, Status still shows, just without counts.
- File-type icons: `fileIcon(path)` uses an extension map in the Nerd set and returns `""` in the unicode set, so `BRANCHY_ICONS=unicode` shows no icon column.

## Assumptions
- Untracked rows show no count (user decision).
- The folder tree toggle is out of scope (user decision).
- ⚠ `diff --cached` on an unborn branch compares against the empty tree (git ≥2.30). The temp-repo test in task 1 has to prove this.
- Each status refresh costs two extra git calls, which is acceptable. They are skipped when `Status.Files` is empty.

## Touches
- `internal/git/stage.go` (modify), `internal/git/stage_test.go` (modify)
- `internal/ui/msgs.go`, `load.go`, `status.go`, `styles.go`, `render.go`, `mouse.go` (modify)
- `internal/ui/status_test.go` (new), existing UI tests that match the old tag text
- `docs/keys.md` (unchanged), `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`

## Risks
- Many UI tests match screen text. Some may assert the old `staged`/`changed`/`new` tags or depend on row positions that move by one when headings come in. Run the whole `./internal/ui` suite after task 4 and fix those assertions; don't weaken them.
- Hunk staging restores the selection by id (`hunkFile`). Heading rows must not change entry ids (`sec digit + name`), or the selection is lost after staging a hunk.
- A rename shows up as D+A in Status (`--no-renames`), so counts keyed by path line up. Don't switch to `-M` without changing both.
