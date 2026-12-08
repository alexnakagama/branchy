Status: done 2026-12-08

Shipped as M22; see [ADR 0016](../../decisions/0016-commit-push-ux.md), which records where it differs from this plan: no `--force-if-includes` (a no-op with a pinned lease), `F` only where a plain push goes, `P` always names one refspec, the draft lives on `statusView`, and `c` opens the editor before the staged list loads.

# Commit and push UX (M20)
**Goal:** Pushes say what they did and handle a rejection. Force push shows what it overwrites and pins its lease. The commit editor shows what's staged, helps with the subject line, and keeps a cancelled draft.   **ADR:** write `docs/decisions/0016-commit-push-ux.md` (task 11)

## Decisions
- `P` stays confirm-free. On success the info line says "pushed N commits to origin/x" (or "new branch origin/x", or "already up to date").
- Push runs with `--porcelain` (no `--quiet`) through `RunAllow` with exit code 1 allowed, so a rejected ref is read from the per-ref `!` line, not from English stderr. Any other failure still goes through the normal error path.
- Rejection (`!`, remote has commits HEAD lacks): fetch automatically, then open the existing `b` rebase confirm aimed at the upstream (`startIntegrate(kindRebase, …)`). Nothing is pushed automatically afterwards. A pending flag works like `br.askRemote`.
- `F` confirm comes from `ForcePreview`: the commits going out (`@{u}..HEAD`) and the ones overwritten (`HEAD..@{u}`), via `ListCommits`. The confirm records the tracking hash. The push uses `--force-with-lease=refs/heads/<remoteref>:<hash>` with `--force-if-includes`. If the tracking ref moved since the preview, it is refused with "changed since the preview; refresh".
- Remote and branch name come from `for-each-ref --format=%(upstream:remotename)%x1f%(upstream:remoteref)`, not from splitting "origin/x".
- Push summaries need text beyond `err`: add `mutateInfo` next to `mutate` in `internal/ui/ops.go`, and an `info` field on `opDoneMsg` that `onOpDone` uses in place of "name: done".
- Staged stats: `StagedChanges` runs `diff --cached --numstat -z` and reuses `parseNumstat` (compare.go). `startCommit` loads it in a Cmd before opening the editor, like `startAmend`.
- Editor (components): a subject counter (dim, then warning style past 72), a hint when line 2 isn't blank, and generic `Footer []string` lines that the UI fills with the staged files. It stays free of git.
- Draft: `App.commitDraft` in memory. Saved on cancel and on submit, cleared when a commit succeeds. Not used for amend. The modal gets an `onCancel func(value string)`.
- Amend warning without a git call: `a.repo.Upstream != "" && a.repo.Ahead == 0` means HEAD is on the remote, so the title says "already pushed; needs a force push".

## Assumptions
- ⚠ `startIntegrate` works with a `git.Branch` built for the remote-tracking upstream (found in `a.br.branches` after the fetch's refresh). If the list isn't loaded yet, it falls back to a synthesized `Branch{Name, Ref, Remote: true}`. Check which fields `integrateMsg`/`onIntegrate` read.
- `--force-if-includes` and `%(upstream:remoteref)` are available on the minimum git version (both ≤ 2.30). Tested on 2.56.
- Porcelain push output goes to stdout. A pre-push hook failure gives no `!` line and stays a plain error.

## Touches
- `internal/git/push.go` (new: porcelain parser, `PushResult`, `PushRejectedError`, `ForcePreview`, `ForcePush`), `internal/git/push_test.go` (new), `internal/git/remote.go` (`Push` → porcelain), `internal/git/stage.go` (`StagedChanges`), `internal/git/stage_test.go`
- `internal/ui/ops.go`, `internal/ui/msgs.go`, `internal/ui/remote.go`, `internal/ui/keys.go` (F), `internal/ui/status.go`, `internal/ui/modal.go`, `internal/ui/app.go`, `internal/ui/components/editor.go`, `internal/ui/components/components_test.go`, `internal/ui/remote_test.go`, `internal/ui/flow_test.go`
- `docs/decisions/0016-commit-push-ux.md` (new), `docs/keys.md`, `docs/roadmap.md`, `docs/conventions.md`

## Risks
- The rejection flow crosses two async ops (fetch, then integrate preview) plus a refresh. Stale flags could open a rebase confirm later by surprise: clear the flag on any other op or modal.
- Changing `Push`'s signature breaks existing callers and tests (`TestPushPicksRemote`, `TestForcePushDoesNotPickRemote`, `TestForcePushAndAbortNeedConfirm`). Update them in the same task.
