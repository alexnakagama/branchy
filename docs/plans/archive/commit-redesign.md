Status: done 2026-12-09

# Commit editor redesign
**Goal:** Give the commit editor (`c` in Status, and `A` for amend) the M33 Status look: a summary card under the title, a `Staged` section rule, and colored staged rows with code, icon, path and right-aligned `+N −N`. Visual only.   **ADR:** write `docs/decisions/0029-commit-redesign.md` at the end; builds on [0016](../../decisions/0016-commit-push-ux.md) and [0028](../../decisions/0028-status-redesign.md)

## Decisions
- `components` can't import `ui`, so `ui` pre-renders the styled text and the editor only lays it out. The new fields on `components.Editor` are `Header []string` (card lines, drawn between the title and the text area) and `FooterRight []string` (one right-aligned cell per `Footer` row). The editor stops dimming `Footer` rows, because they arrive already styled.
- Section rule: a new `Section func(title string, n, w int) string` on `components.Theme`, which `ui` sets to `sectionRule`. When it's nil (the component tests), the editor keeps today's dim title line, so the editor can draw the rule at its own width `w`.
- Card line 1 is the branch line from `statusView.header` (name, `trackPills`, `→ upstream`), moved out into `branchLine(h git.Status) string` so Status and the editor share it. Line 2 is `N files +X −Y`, set when `stagedMsg` arrives. Amend shows line 1 only.
- The rule reads `Staged` with no count (`n = -1`), because the card already gives N. `…and N more` stays.
- Rows are code · icon+path on the left and `fileCounts(f)` on the right. The code is green (staged, like Status), the counts are green/red, and binary files show `bin` dim. The `+N -N` prefix rows go away.
- Rejected: padding the counts into the left string in `ui`, because `ui` doesn't know the editor's width (`min(max(width-10,30),80)`).

## Assumptions
- `fileCounts` (`internal/ui/compare.go:127`) already renders `+N −N` and `bin` in the Status style. ⚠ Check its output before reusing it in a row.
- Header lines count toward the editor's fixed height, so the text area keeps at least 3 rows and the box never grows taller than `height`.
- No new git calls: the branch line comes from `a.repo`, and the counts come from the existing `StagedChanges`.

## Touches
- `internal/ui/components/editor.go`, `components.go`, `components_test.go` (modify)
- `internal/ui/status.go`, `commit.go`, `theme.go` (modify)
- `internal/ui/commit_test.go`, `status_test.go` (modify)
- `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`

## Risks
- `TestCommitEditorShowsStagedAndKeepsDraft` matches `1 file staged` and `+2 -0 b.txt`. Update it to the new text (`1 file`, `b.txt`, `+2`) without weakening it.
- Truncating a left part that carries ANSI codes: use `ansi.Truncate` on the left part to `w - width(right) - 1`, never on the joined row, or the counts get cut off.
- A narrow modal (w=30) with a long path: the right cell has to stay visible, and the path is the part that shrinks.
