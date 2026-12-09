# 0029: Commit editor redesign (M34)

Status: accepted (2026-12-09), implemented. Builds on [0016](0016-commit-push-ux.md) and [0028](0028-status-redesign.md).

## Decision
The commit editor (`c`, and `A` for amend) gets the Status look. The change is visual only.

1. **Summary card.** Under the title: the branch line of the Status card (`branchLine`, shared with `statusView.header`), then `N files +X −Y` once the staged list arrives. Amend shows the branch line only.
2. **Section rule.** The staged list opens with a `Staged` rule drawn by `sectionRule`, without a count, since the card gives it. `…and N more` stays.
3. **Rows.** Status letter (green), file icon and path on the left, `fileCounts` (`+N −N`, or `bin`) right-aligned.
4. **Layout split.** `components` can't import `ui`, so `ui` renders the styled text and the editor only lays it out: `Editor.Header`, `Editor.Footer` and `Editor.FooterRight` arrive styled, and `Theme.Section` draws the rule at the editor's own width (nil leaves a dim title line). The header counts toward the box height. In a row too narrow for both parts, the left one is truncated and the counts stay.

## Rejected
- Padding the counts into the left string in `ui`: `ui` doesn't know the editor's width.

## Cost and limits
- No new git calls: the branch line and status letters come from the last status, the counts from `StagedChanges`.
- A letter is blank when the last status doesn't have the path as staged.
- `StagedChanges` detects renames (`-M`) and Status doesn't (`--no-renames`), so a rename is one row marked `A` here, and the card can count fewer files than Status.

## Deviations from the plan
- `StagedChanges` doesn't set `ChangedFile.Status`, so `withCodes` fills it from the status files.
