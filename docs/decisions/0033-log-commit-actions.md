# 0033: Log commit actions (M38)

Status: accepted (2026-12-10), implemented. Extends [0008](0008-cherry-pick.md) (cherry-pick) and [0009](0009-reflog-recovery.md) (reset).

## Decision
The commit selected in Log can be reverted, cherry-picked, reset to or checked out.

1. **Keys** are `V` revert, `R` reset (as in Reflog), `K` cherry-pick (as in Branches) and `o` checkout detached. All are also in the palette.
2. **Revert is a full operation.** `C`, `S` and `X`, the banner and the footer handle it like a cherry-pick. It uses git's default message.
3. **Merge commits** are refused for revert and cherry-pick: both would need a parent to be chosen. `Revert` checks it again in `internal/git`.
4. **Preconditions.** `V` and `K` follow `integrateRefusal` (operation in progress, detached, unborn, tracked changes). `R` allows tracked changes in every mode and refuses the rest. `o` refuses only an operation in progress; git refuses to overwrite local changes.
5. **Reset** is one `Runner.Reset(mode, wantBranch, wantHead, target)` for soft, mixed, keep and hard. `ResetKeep` wraps it, so Reflog behaves as before.
6. **Mode choice** is a new single-select `components.Choice`, followed by a confirm. Every reset confirm starts on Cancel; only hard is styled destructive, and with tracked changes it says they are discarded. The confirm says the old tip stays in Reflog.
7. **Stale screen.** Revert, cherry-pick and reset pass the HEAD on screen (reset also the branch), and are refused with `ErrPreviewStale` if it moved.
8. **Detached checkout** is `switch --detach`, after a confirm that explains what a detached HEAD is.

## Rejected
- Typing the reset mode into a prompt: error-prone, and the choice dialog can be reused.

## Cost and limits
- Uncommitted work discarded by a hard reset can't be recovered.
- `git reset --hard` also overwrites an untracked file that is in the way of a file in the target commit. The confirm doesn't say so.
- "Uncommitted changes" is read when the mode dialog opens, so a file changed while it is open doesn't change the confirm text.
- `V`, `K` and `R` need the HEAD commit among the loaded rows; otherwise they ask for `a` (all history).

## Deviations from the plan
- `Reset` lives in a new `internal/git/reset.go`, not in `reflog.go`.
- `Confirm.FocusCancel` was added so soft, mixed and keep start on Cancel without being styled destructive.
