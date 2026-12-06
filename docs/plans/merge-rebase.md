# Plan: Merge and rebase from the Branches view (M9)

> **Status:** all six steps done and reviewed. Review follow-ups: `Merge`/`Rebase` also enforce the in-progress, detached and unborn rules in the git layer (same order as the UI); the rebase preview counts `Replayed` (no merges, no cherry-picked twins) and says what is dropped; the stale error falls back to the ref when the name is empty. The suggestion to always pass the full ref was checked and rejected: git keeps `refs/heads/` in the merge message.

## Goal
Make the existing `m` (merge) and `b` (rebase) in the Branches view safe and complete. Before anything runs, the app refuses states that would end badly. The confirm says what will actually happen. A conflicted merge or rebase can be finished (`C` continue, `S` skip) without leaving branchy. Merge and rebase also get the git-layer and UI tests they lack today.

## Requirements
- **Confirmed:**
  - Continue and skip in the app: `merge --continue`, `rebase --continue`, `rebase --skip`.
  - A preview in the confirm: commits incoming, fast-forward or merge commit, commits rewritten, how many of those are already pushed. "Already up to date" is refused before the confirm opens.
  - A preflight: refuse when an operation is in progress, HEAD is detached, the repo is unborn, or tracked files have changes.
  - Missing tests for merge and rebase.
  - Rebase direction stays "HEAD onto selected" only.
- **Assumptions** (⚠ = worth checking):
  - ⚠ **A dirty tree means tracked changes**, staged or unstaged. Untracked files are allowed; git itself refuses if they would be overwritten. Merge is refused on a dirty tree too, even though git would allow it. The reason: `merge --abort` can't always rebuild uncommitted changes. This overrides `rebase.autoStash` for rebases started from branchy.
  - **Keys:** `C` = continue and `S` = skip. Both are global, like `X`, because the banner shows in every view. Neither key is bound today.
  - **Confirms:** Continue needs none, because it only finishes what the user staged. Skip gets a destructive confirm (default Cancel), because it drops the conflict-resolution work for that commit. The rebase confirm is destructive only when it rewrites commits (`Outgoing > 0`).
  - **Merge confirm wording:** "can fast-forward", not "will", because `merge.ff=false` in user config can still force a merge commit.
  - **Merge options** stay git's defaults: no `--no-ff` / `--squash` / `--ff-only` choice.
  - **Stale preview:** the mutation refuses if HEAD or the target moved since the preview. This mirrors the stash stale-hash rule.
- **Out of scope:**
  - Continuing a cherry-pick, revert or `am`. The banner keeps saying "finish it outside branchy".
  - A conflict-resolution UI.
  - Interactive rebase.
  - Rebasing the selected branch onto HEAD.
  - Merge strategy options.
  - Offering "stash and merge" on a dirty tree, the way "stash and switch" works.

## Codebase findings
- **Git layer:**
  - `internal/git/actions.go:107-127`: `Merge(ctx, b)` runs `merge --no-edit <b.Ref>`, `Rebase(ctx, b)` runs `rebase <b.Ref>`, and `Abort(ctx, op)` runs `<op> --abort`.
  - None of these has a test in `actions_test.go`.
  - `b.Ref` is a full ref from `for-each-ref` (`refs/heads/...`, `refs/remotes/...`), so it can't start with `-`. It is still not passed after `--end-of-options`, against `docs/conventions.md`.
- **UI:**
  - `internal/ui/branches.go:171-186`: `m` and `b` refuse only `b.Current`, then `a.confirm(...)`, then `a.mutate(...)`.
  - `a.headName()` gives the HEAD label.
- **In-progress state:**
  - `git.Runner.InProgress` (`internal/git/status.go:145`) returns `OpMerge`, `OpRebase`, `OpAm`, `OpCherryPick` or `OpRevert`.
  - It is loaded on every refresh into `a.op` (`internal/ui/app.go:323`).
  - `a.repo` is a `git.Status` with `Detached`, `Initial`, `Upstream` and `HasConflict`, plus `Files` with `Staged()`/`Unstaged()`/`Untracked()`.
- **Banner:** `bannerText()` (`app.go:604-617`) tells the user to continue outside branchy. The abort flow is `abortOp()` (`app.go:512`), the model for the new continue/skip code.
- **Async-then-modal pattern:** `startAmend()` (`internal/ui/status.go:200`) sets `a.busy`, runs a read in a Cmd and returns `amendMsg`. Update clears `busy` and opens the modal (`app.go:184`). The preview follows this pattern exactly.
- **Editor:** the runner forces `GIT_EDITOR=true` (`internal/git/runner.go:157`), so `merge --continue` and `rebase --continue` accept git's prepared message and never open an editor. No extra flags are needed.
- **Confirm modal:** `components.NewConfirm(text, destructive)` (`internal/ui/components/confirm.go`) takes multi-line, already sanitized text. A destructive confirm starts on Cancel.
- **Keys:** bindings and `helpText` live in `internal/ui/keys.go`. Footer hints are in `app.go:746`. The docs are `docs/keys.md`.
- **Tests:**
  - The UI flow harness is in `internal/ui/harness_test.go`: `startApp`, `press`, `drain`, `gitIn`, `mustContain`.
  - `TestStagingConflictedFileAsksFirst` (`flow_test.go:252`) already builds a merge conflict and can serve as the template.
  - The git integration helpers are in `internal/git/helpers_test.go`.
- **Docs pattern:** every feature has an ADR in `docs/decisions/` and a roadmap milestone section (M7, M8) that is marked implemented when done.

## Approach
Three layers. All git calls happen in Cmds.

1. **Preview, in the git layer** (`internal/git/integrate.go`, new). `Integration(ctx, ref)` returns:
   ```go
   type Integration struct {
       Head, Target string // full hashes when the preview was taken
       Incoming     int    // commits in Target not in HEAD  (HEAD..Target)
       Outgoing     int    // commits in HEAD not in Target  (Target..HEAD), rebase rewrites these
       Pushed       int    // of Outgoing, how many are already on HEAD's upstream (0 without one)
   }
   ```
   It is built from:
   - `rev-parse --verify --end-of-options HEAD^{commit} <ref>^{commit}`
   - `rev-list --left-right --count --end-of-options <head>...<target> --` (the parser is `parseLeftRight`)
   - `rev-parse --verify --quiet --end-of-options @{upstream}` with `RunAllow` exit 1 meaning "no upstream"
   - when there is an upstream: `rev-list --count --end-of-options <head> ^<target> ^<upstream> --`. `Pushed = Outgoing - that`.

   It counts on hashes, not names, so the counts and the hashes describe the same commits.
2. **Mutations, in the git layer.**
   - `Merge` and `Rebase` take the preview (`want Integration`). They refuse a ref outside `refs/heads/` / `refs/remotes/`. Right before running they re-resolve HEAD and the ref. If either differs from `want`, they refuse with "HEAD or <branch> changed since the preview; refresh".
   - New `Continue(ctx, op)` runs `merge --continue` or `rebase --continue`.
   - New `Skip(ctx)` runs `rebase --skip`.
   - Both re-check `InProgress` first and refuse a mismatch.
3. **UI** (`internal/ui/integrate.go`, new).
   - `m`/`b` run a synchronous preflight on the loaded state for instant feedback. They then start a Cmd (`busy = "checking merge"`) that re-reads `Status` + `InProgress`, repeats the preflight on fresh state, and computes `Integration`.
   - The Cmd returns `integrateMsg`. Update then shows a refusal or "already up to date", or opens the confirm built by `previewText`.
   - On yes, `a.mutate` runs `Merge`/`Rebase` with the preview.
   - `C`/`S` run `continueRefusal`/`skipRefusal` on loaded state, then `a.mutate`.
   - The banner names `C`/`S`/`X` and says whether conflicts remain.

The preflight and the confirm text are pure functions of `(kind, git.Status, git.Operation, Integration)`, so they get table tests without a repo.

**Rejected:** passing the target hash to `git merge` to make the stale check atomic. The merge commit message would then read "Merge commit 'abc123'" instead of "Merge branch 'feature'". The re-resolve-then-run window is the same size as the one stash already accepts.

## Steps

### 1. Record the decision and the milestone
- [x] **Status:** ✅ Done.
- **Files:** `docs/decisions/0006-merge-rebase-flow.md` (new), `docs/roadmap.md` (modify)
- **Change:**
  - Write ADR 0006, in the format of 0004/0005, with these rules:
    1. The confirm shows a git-computed preview, and the mutation refuses if HEAD or the target moved since.
    2. Merge and rebase need no tracked changes; untracked files are allowed.
    3. Continue/skip cover merge and rebase only.
    4. No conflict-resolution UI; conflicts are still resolved in an editor and staged with `space`.
  - Add an "M9: Merge and rebase flow (planned, see ADR 0006)" section to the roadmap, with the build order below.
  - Update `docs/architecture.md:40` ("resolving them happens outside the app") only in step 6.
- **Done when:** the ADR and the roadmap section exist, and the links resolve.
- **Depends on:** none

### 2. Git layer: `Integration` preview
- [x] **Status:** ✅ Done. The no-upstream exit code is 1 (also for a gone upstream and a detached HEAD), as expected. Also a `rev-list --count` parser (`parseCount`, strict digits) and `Integration.UpToDate()`.
- **Files:** `internal/git/integrate.go` (new), `internal/git/integrate_test.go` (new)
- **Change:**
  - Add the `Integration` struct, `Runner.Integration(ctx, ref)` and `parseLeftRight(out string) (left, right int, err error)`, as described in Approach.
  - Wrap errors the same way as the other git functions.
  - Tests:
    - **Fixture table for `parseLeftRight`:** `"3\t5\n"`, `"0\t0\n"`, `""`, `"3 5\n"`, `"x\t1\n"`, and a missing newline.
    - **Integration tests in a temp repo:**
      - Fast-forward case: Incoming 2, Outgoing 0.
      - Diverged: 2, 1.
      - Up to date: 0, n.
      - Target is a remote-tracking ref.
      - With a bare remote and upstream: Pushed is 1 of 2 outgoing.
      - No upstream: Pushed 0, no error.
- **Done when:** `go test ./internal/git -run 'Integration|LeftRight'` passes, and the full verify command is green.
- **Depends on:** none (can run in parallel with step 3)

### 3. Git layer: guarded merge and rebase, plus continue and skip
- [x] **Status:** ✅ Done. Deviations: `Merge`/`Rebase` also refuse tracked changes right before running (`ErrTrackedChanges`, via new `Status.HasTrackedChanges`), closing the window while the confirm is open, and pass `--no-autostash --end-of-options`. The merge passes the short name when `rev-parse --symbolic-full-name` maps it to exactly `b.Ref` (the old code produced "Merge branch 'refs/heads/x'"). The old `status_test.go` callers were updated.
- **Files:** `internal/git/actions.go` (modify), `internal/git/actions_test.go` (modify), `internal/ui/branches.go` (modify the call sites only)
- **Change:**
  - **Signatures:** `Merge(ctx, b Branch, want Integration)` and `Rebase(ctx, b Branch, want Integration)`.
    - Refuse a `b.Ref` that is not under `refs/heads/` or `refs/remotes/`.
    - Re-resolve HEAD and the ref, and refuse on a mismatch with `want`.
    - Then run the command as today. Keep `--no-edit` for merge.
  - **New functions:**
    - `Continue(ctx, op Operation)`: `merge --continue` / `rebase --continue`. Any other op returns "continue the <op> outside branchy".
    - `Skip(ctx)`: `rebase --skip`.
    - Both call `InProgress` first and refuse if it isn't the expected op.
  - **Interim call sites:** for this step, update `branches.go` to compute `Integration` inside the mutate closure, right before the merge/rebase. This keeps the build green; step 4 replaces it.
  - **Integration tests:**
    - **Merge:**
      - A fast-forward merge.
      - A merge commit created without an editor (2 parents).
      - A conflict returns an error and leaves `InProgress == OpMerge`.
      - After the conflict is resolved and staged, `Continue(OpMerge)` creates the merge commit and the op is cleared.
      - A HEAD that moved after the preview is refused, and nothing changes.
      - A bad ref prefix is refused.
    - **Rebase:**
      - A clean rebase.
      - A conflict leaves `OpRebase`.
      - `Continue` with the conflict still unmerged returns an error and the op stays.
      - After the conflict is resolved, `Continue` finishes.
      - `Skip` drops the conflicting commit and finishes.
    - **Refusals:** `Continue`/`Skip` with nothing in progress, and `Skip` during a merge.
- **Done when:** `go test ./internal/git` passes, the app builds, and the verify command is green.
- **Depends on:** 2 (for the `Integration` type)

### 4. UI: preflight and the preview confirm for `m` / `b`
- [x] **Status:** ✅ Done. `integrateMsg` also carries `head` (the branch name from the fresh status) for the confirm text. A refusal from fresh state also triggers a refresh, so the screen matches.
- **Files:** `internal/ui/integrate.go` (new), `internal/ui/msgs.go` (modify), `internal/ui/branches.go` (modify), `internal/ui/app.go` (route `integrateMsg`), `internal/ui/integrate_test.go` (new)
- **Change:**
  - **Pure functions:**
    - `integrateRefusal(kind string, st git.Status, op git.Operation) string`. Messages, in this order:
      - op in progress: "a merge is already in progress: C to continue, X to abort"
      - detached: "HEAD is detached: switch to a branch first"
      - unborn: "needs at least one commit"
      - tracked changes: "commit or stash your changes first (s in Status); untracked files are fine"
    - `previewText(kind, head, target string, in Integration) (text string, destructive bool)`. All names are sanitized. Wording:
      - Merge, Outgoing 0: "Merge feature into main?\n3 commits incoming; can fast-forward (no merge commit)."
      - Merge, Outgoing > 0: "…; main has 2 commits of its own, so a merge commit is created."
      - Rebase: "Rebase main onto feature?\nReplays 2 commits of main on top of 3 new ones." plus "1 of them is already pushed: you will need a force push (F)." when `Pushed > 0`.
      - Rebase with Outgoing 0 says "fast-forward, nothing is rewritten" and is not destructive.
  - **Message:** `integrateMsg{kind string; branch git.Branch; in git.Integration; refusal string; err error}`.
  - **`startIntegrate(kind, b)`**, which replaces the bodies of the `m`/`b` cases in `branchesKey`:
    1. Run `guardBusy`, the existing self-check and `integrateRefusal` on `a.repo`/`a.op`/`a.br.detached`.
    2. Set `a.busy = "checking " + kind`.
    3. In a Cmd with `readTimeout`, run `Status` + `InProgress` → `integrateRefusal` → `Integration(b.Ref)`.
  - **Update on `integrateMsg`:**
    1. Clear busy.
    2. Show an err or refusal in `a.err`.
    3. If `Incoming == 0`, set `a.info` to "already up to date with <branch>".
    4. Otherwise `a.confirm(previewText(...))`, whose yes runs `a.mutate(kind, localTimeout, Merge/Rebase(ctx, b, in))`.
  - **Unit tests:** table tests for `integrateRefusal` and `previewText`, covering each branch of the wording and the destructive flag.
- **Done when:**
  - `go test ./internal/ui -run 'Refusal|PreviewText'` passes.
  - Pressing `m` on a branch two commits ahead shows "can fast-forward" in the modal (checked in step 6).
  - The verify command is green.
- **Depends on:** 2, 3

### 5. UI: `C` continue, `S` skip, and the banner
- [x] **Status:** ✅ Done. Banner wording was shortened slightly so the keys fit in 100 columns. The singular conflict message reads "resolve it and stage it".
- **Files:** `internal/ui/keys.go`, `internal/ui/app.go`, `internal/ui/integrate.go`, `internal/ui/integrate_test.go`
- **Change:**
  - **Bindings:** add `kContinue` (`C`, "continue merge/rebase") and `kSkip` (`S`, "skip commit in rebase") next to `kAbort`. Handle them in `handleKey` next to `kAbort` (`app.go:247`).
  - **`continueRefusal(st, op) string`:**
    - nothing in progress: info "nothing to continue"
    - cherry-pick/revert/am: "finish the <op> outside branchy, or X to abort"
    - `HasConflict`: "N conflicted files left: resolve them and stage with space in Status"
    - rebase with unstaged tracked changes: "stage or discard unstaged changes first"
  - **`skipRefusal(op) string`:** for anything but a rebase, "skip only applies to a rebase".
  - **Running them:**
    - `C` runs `a.mutate("continue "+op, localTimeout, Continue)` with no confirm.
    - `S` opens a destructive confirm: "Skip the commit being replayed? Its changes, including any conflict resolution, are dropped from the rebased branch." Yes runs `a.mutate("skip", ...)`.
  - **`bannerText()`:**
    - Merge, conflicts left: " MERGE IN PROGRESS: resolve conflicts, stage them (space in Status), then C to continue, or X to abort "
    - Merge, conflicts resolved: " MERGE READY: C to commit the merge, or X to abort "
    - Rebase: the same two forms, mentioning `S` to skip.
    - Other ops are unchanged.
  - **Help and footer:** update `helpText`, and add `C`/`S` to the footer hints when `a.op` is merge or rebase.
  - **Unit tests:** table tests for `continueRefusal`, `skipRefusal` and `bannerText`.
- **Done when:** the unit tests pass, `?` help lists `C` and `S`, and the verify command is green.
- **Depends on:** 3 (can run in parallel with step 4)

### 6. Flow tests, docs, review
- [x] **Status:** ✅ Done. Flow tests live in `internal/ui/integrate_flow_test.go` (isolated from global git config). Also fixed `errLine` to split on `\r` (git's progress output showed as `Rebasing (1/1)?error: …`).
- **Files:** `internal/ui/flow_test.go`, `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`, `docs/decisions/0006-merge-rebase-flow.md`
- **Change:**
  - **Flow tests** against a temp repo:
    - `m` on an up-to-date branch: info, no modal.
    - `m` with a modified tracked file: refusal, no modal, `busy` empty.
    - `m` on a fast-forwardable branch: the modal says "can fast-forward"; `y` moves HEAD.
    - `b` where HEAD has a pushed commit: a destructive modal (Cancel focused) that mentions "force push"; `n` leaves HEAD unchanged.
    - A merge conflict via `m`/`y`, the banner, editing the file, then `2`, `space`, `y` (mark resolved), the banner changes to READY, `C`: a merge commit with 2 parents, and the banner is gone.
    - A rebase conflict via `b`/`y`, then `S`: the confirm defaults to Cancel; `y` finishes the rebase.
    - `C` while busy is refused.
    - `C` with conflicts left sets err.
  - **Docs:**
    - Add `C`/`S` to `docs/keys.md` and update its `m`/`b` rows (preview, preflight).
    - Update `architecture.md`: the views note at line 40 and the `actions.go` bullet. Add a short "Merge and rebase (M9)" section.
    - Add a conventions bullet: "merge/rebase run against a preview; refuse if HEAD/target moved; tracked changes refuse the operation".
    - Mark M9 implemented, and set the ADR status to implemented.
  - **Review:** run the code reviewer and fix its findings.
- **Done when:** `gofmt -l . && go vet ./... && go test ./...` is green and the docs match the keys in `keys.go`.
- **Depends on:** 4, 5

## Testing strategy
- **Parsers:** a fixture table for `parseLeftRight` (step 2), per the "every parser has a fixture test" rule.
- **Git layer:** integration tests in `t.TempDir()` repos using `helpers_test.go`.
  - They cover fast-forward, a merge commit, conflict → continue, conflict → skip, the stale-preview refusal, the ref-prefix refusal, and pushed-commit counting against a bare remote.
- **UI pure logic:** table tests for refusal, preview and banner text. No repo is needed.
- **UI flows:** `flow_test.go` drives real keys through `press`/`drain` against a temp repo. `TestStagingConflictedFileAsksFirst` is the template for building conflicts.
- **Verify** after every step: `gofmt -l . && go vet ./... && go test ./...`.

## Risks & open questions
- **`rev-parse --verify --quiet @{upstream}` exit code when there is no upstream.** I expect 1, but it may be 128 on some versions. Step 2's "no upstream" test pins it. If it is 128, check `Status.Upstream == ""` before the call instead.
- **`--end-of-options` on `rev-parse`/`rev-list` with git 2.30.** It is already used by `log` and `stash` here, so it should be fine. The minimum-version TODO in the roadmap still applies.
- **Refusing merge on any tracked change is stricter than git.** Users who often merge with unrelated local edits may find it annoying. This is a product call; it is easy to relax later to "refuse only when the changed paths overlap the merge".
- **A rebase can outlive `localTimeout` (2 min)** on large histories or slow hooks. Cancellation leaves the rebase in progress, and the banner plus `C`/`X` now handle that state. Raise the timeout if it shows up in practice.
- **Possible double `C`:** after `rebase --continue` stops on the next conflict, the error goes to the status bar and the banner reappears. The user must not mistake the earlier "continue rebase: done" info for success. `opDoneMsg` only sets `info` on success, so this is fine; the flow test checks it.
