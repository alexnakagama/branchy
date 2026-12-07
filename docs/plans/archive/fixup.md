Status: done 2026-12-07

# M18: Fix staged changes into an earlier commit
**Goal:** In Status, `M` (meld) folds the staged changes into a chosen commit on the current branch since the default base, with the same confirm and conflict flow as `i`.   **ADR:** docs/decisions/0015-fixup.md (written in task 7; builds on 0014)

## Decisions
- Reuse the M17 engine: the new `Runner.Fixup` commits the staged changes with `commit --fixup=<target>` (hooks run), rescans, and runs `InteractiveRebase` with a todo where the new tip commit is moved right after the target as `ActionFixup`. No `--autosquash`: `runRebase` passes `--no-autosquash`, and an explicit todo keeps the guards (`checkPlanRange`, the `exec test` head guard).
- The commit is picked in the existing `rebaseView` in a `fixup` mode (j/k, enter, esc; plan keys `p s f d r J K` off). That gives the commit diff on the right for free. A new single-select component was rejected: there is no list picker in `components/`, and it would lose the detail pane.
- `fixupRefusal(st, op)` is separate from `integrateRefusal`, because that one refuses staged changes. It refuses: nothing staged, unstaged changes to tracked files ("stash or stage them first", per the answer to the second question), conflicts or an operation in progress, a detached or unborn HEAD.
- The scan reuses `Runner.RebaseScan`, so it keeps the same 200-commit cap, merge-commit refusal and requirement for a default base.
- A fixup into the tip commit goes through the same path (no separate `--amend` branch), so there is one code path and one confirm.
- The confirm (default Cancel) names the target and says how many commits are rewritten from the target to the tip, how many are already pushed, and the reflog entry to undo it. It is built by `fixupConfirmText`, modelled on `rebaseConfirmText`.

## Assumptions
- `M` is unbound in Status and globally (keys.go). Branches `m` (merge) is lowercase, so it doesn't clash.
- ⚠ If the commit succeeds but the rebase refuses to start (for example HEAD moved in between), the `fixup!` commit stays at the tip. The error says so and points at `i` to fold it, or `5` to undo it. Nothing is rolled back automatically.
- ⚠ On a conflict, `X` aborts the rebase but leaves the `fixup!` commit at the tip. Documented, not undone.

## Touches
- `internal/git/fixup.go` (new: `fixupSteps`, `Runner.Fixup`), `internal/git/fixup_test.go` (new)
- `internal/ui/fixup.go` (new: `fixupRefusal`, `startFixup`, `fixupConfirmText`, `confirmFixup`), `internal/ui/fixup_flow_test.go` (new)
- `internal/ui/keys.go` (`kMeld`), `internal/ui/status.go` (`statusKey`), `internal/ui/irebase.go` (`rebaseView` fixup mode, `rebaseKey`, `onRebaseScan`)
- `docs/decisions/0015-fixup.md` (new), `docs/keys.md`, `docs/architecture.md`, `docs/roadmap.md`

## Risks
- `rebaseView` takes on a second mode. The mode check has to sit in `rebaseKey` before any plan key, or `f`/`d` would edit a plan that never runs.
- `RebaseScan` runs before the commit and HEAD then moves by one commit. `Fixup` has to check that the new HEAD's parent is `want.Head` before it builds the steps, or it could fold into a stale list.
