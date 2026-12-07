# Remote branch management (M16)
Status: done 2026-12-07
**Goal:** From the Branches view: set or unset a branch's upstream, push a branch with no upstream to a remote you pick when there are several, and delete a branch on its remote, guarded by a lease.   **ADR:** `docs/decisions/0013-remote-branches.md` (written in task 1)

## Decisions
- `u` on a local branch opens a prompt prefilled with the current upstream, or `<only-or-first remote>/<short>`. Empty input unsets (`branch --unset-upstream`). Otherwise the input must name an existing `refs/remotes/<x>`, then `branch --set-upstream-to=refs/remotes/<x> -- <name>`. Reason: one key and one prompt, the same shape as `R`.
- Push with no upstream and several remotes: `P` opens a prompt listing the remotes (validated against `Remotes()`), then pushes with `--set-upstream <remote> HEAD`. Today this case is an error. A new `PushTo(ctx, remote)` keeps `Push` as it is for every other case.
- `d` on a remote-tracking branch confirms (destructive, defaults to Cancel, text "Delete <remote>/<short> ON THE REMOTE?"), then runs `push --force-with-lease=refs/heads/<short>:<hash> <remote> --delete refs/heads/<short>`. The lease uses the hash we display, so if someone moved the branch since our last fetch, the delete is refused. Today `d` on a remote branch shows "only local branches can be deleted".
- `D` stays refused on remote branches. A lease-less remote delete is not offered.
- Everything runs through `a.mutate`, `a.confirm` and `a.openPrompt` (`internal/ui/app.go:590/643/652`). All git work goes in `internal/git/remote.go` (new).
- Rejected alternative: a separate Remotes view. Out of proportion for three actions on branches the list already shows.

## Assumptions
- ⚠ `--force-with-lease=<ref>:<hash>` combined with `--delete` refuses a stale delete on git 2.30+. Task 2 proves this with a test (move the bare remote's branch, then expect a refusal).
- Remote names and branch shorts go through the existing ref validation (`ValidateBranchName` style) and `--end-of-options` where git accepts it.
- Remote-branch deletion does not touch the local twin or its upstream config. The twin then shows `gone` after the refresh, and the existing `c` cleanup handles it.
- `u` is free: no binding in `internal/ui/keys.go`.

## Touches
- `internal/git/remote.go` (new): `SetUpstream`, `UnsetUpstream`, `PushTo`, `DeleteRemoteBranch`
- `internal/git/remote_test.go` (new), using `addRemote`/`commit` from `internal/git/helpers_test.go`
- `internal/git/actions.go` (modify): `Push` (l.380) returns a typed `ErrAmbiguousRemote` so the UI can tell this case apart without matching error text
- `internal/ui/keys.go` (`kUpstream`), `internal/ui/branches.go` (`branchesKey` l.209, `deleteBranch` l.315), `internal/ui/app.go` (`kPush` handling l.269)
- `internal/ui/remote_test.go` (new), using the helpers in `internal/ui/harness_test.go`
- `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`, `docs/decisions/0013-remote-branches.md`

## Risks
- A remote delete is outward-facing and can't be undone from branchy (the reflog view only sees local refs). The confirm must name the remote and the hash, which lets the user recreate the branch by hand.
- The push prompt during a network op: `PushTo` must respect the existing one-mutation-at-a-time rule (`a.mutate` refuses while busy).
- Remote auth prompts (ssh passphrase, credential helper) would hang. The existing `Push` already has this behaviour and timeout; reuse its timeout, don't invent a new one.
