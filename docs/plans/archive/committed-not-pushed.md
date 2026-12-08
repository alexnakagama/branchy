Status: done 2026-12-08
# Committed, not pushed (Status section)
**Goal:** Status lists, below the working-tree sections, the files changed by local commits that aren't pushed yet, with +/− counts. Selecting a file shows its diff for that range. The section is read-only.   **ADR:** none yet (write 0017 at the end). Builds on ADR 0010 (compare) and 0016 (commit/push UX).

## Decisions
- Range is `merge-base(base, HEAD)..HEAD`, so commits that are only on the remote never show up (same rule as Compare).
- Base is HEAD's upstream (`@{upstream}`, full ref). With no upstream, or a gone one, it falls back to `DefaultBase`. With neither, the section is empty.
- One combined row per file across all unpushed commits, with net counts. No grouping by commit.
- Reuse Compare's git code: move the merge-base→files half of `Compare` into a private helper, so no parser is duplicated.
- Load it in the same Cmd as `Status` (one refresh, one seq). Skip it with no extra git calls when the upstream is counted and `Ahead == 0`.
- An error loading it never fails Status. The section just stays empty and the error is ignored, like the `merged` tag hint.
- Diff via the existing `CompareDiff` with pinned hashes. Detail key prefix `committed:`.

## Assumptions
- New section `secCommitted` goes last in `sectionOf` order. Tag is `unpushed` (dim cyan), code is the name-status letter, and the +/− cell reuses `fileCounts`.
- Row ids use `'0'+secCommitted` + path. That can't collide with the other sections because the digit differs.
- The detail title names the base: "not pushed · origin/main..HEAD", or "(no upstream) vs main" for the fallback.
- ⚠ The "Working tree clean" empty state (`render.go:198`, `status.go:110`) only checks `len(entries)==0`. With committed rows present the list isn't empty, and that's intended. The right pane then shows the diff, not "clean".
- ⚠ Unborn HEAD gives an empty section. A detached HEAD has no upstream, so it compares against the default base.

## Touches
- `internal/git/compare.go` (modify), `internal/git/unpushed.go` (new), `internal/git/unpushed_test.go` (new)
- `internal/ui/msgs.go`, `internal/ui/load.go`, `internal/ui/status.go`, `internal/ui/hunks.go`, `internal/ui/footer.go` (modify)
- `internal/ui/unpushed_test.go` (new)
- `docs/keys.md`, `docs/architecture.md`, `docs/decisions/0017-unpushed-section.md`

## Risks
- Refresh cost: up to about 6 extra git calls per refresh when ahead or with no upstream. The calls are cheap, but the 5000-file cap applies (same `maxCompareFiles`).
- Something that iterates `a.st.entries` assuming working-tree files: `statusKey` actions, `hunkTarget`, `statusHints`, `statusDetail`. All of them must refuse or branch on `secCommitted`. Check `commit.go`'s staged-file list too, which reads `a.repo.Files`, not entries.
- With an upstream on a local branch (remote `.`), the base is `refs/heads/...`, which is allowed.
