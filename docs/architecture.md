# Architecture

> M0–M19 are implemented. The MVP scope in the roadmap is covered.

## Packages
- `cmd/branchy`: flags (`-C <dir>`, `--no-forge`, `-v`/`--version`, `-h`/`--help`, parsed in `cli.go`), resolves the repo root (`git rev-parse --show-toplevel`), applies the `BRANCHY_*` settings and, in `theme.go`, picks the theme (`BRANCHY_THEME`, `NO_COLOR`, else a background query to the terminal, ADR 0019), then starts the `tea.Program` with a context cancelled on SIGINT/SIGTERM. Exits with a clear error outside a repo or in a bare repo.
- `internal/git`: the only place that runs git.
  - `runner.go`: runs `git -C <root> ...` with a scrubbed environment (`LC_ALL=C`, `GIT_TERMINAL_PROMPT=0`, `GIT_LITERAL_PATHSPECS=1`, `SSH_ASKPASS_REQUIRE=never`, no `GIT_DIR`/`GIT_WORK_TREE`/`*ASKPASS`). Every command runs with `-c core.fsmonitor=false` (a repo's config must not run commands on open) and in its own session (`proc_unix.go`), so nothing can prompt on the tty; cancellation sends SIGTERM to the process group so git can release `index.lock`, with SIGKILL after `WaitDelay`. Remote ops add `-c core.sshCommand=ssh -o BatchMode=yes` only when the user has no ssh command configured. Output is capped at 64 MiB. `runEnv` adds variables for one call (`GIT_SEQUENCE_EDITOR`). `RunAllow` accepts extra exit codes (`diff --no-index`).
  - `branches.go`, `log.go`, `status.go`: commands + parsers into plain structs (`Branch`, `Commit`, `Status`/`FileChange`), plus `FileDiff`, `Show`, `InProgress`.
  - `logsearch.go`: `SearchLog` (`log` filtered by a `LogQuery`, no `--graph`, same records as `ListGraph`) and `HeadCommit`.
  - `graph.go`: `ListGraph` (`log --graph` of HEAD or `--all`, NUL fields, one record per line) into `GraphRow`s and `Ref`s; `logArgs`, shared with `SearchLog`; parsers `parseGraph`, `parseDecor`.
  - `watch.go`: `WatchPaths` (the files git writes) and `Fingerprint` (their mtimes and sizes; stats only, no git process).
  - `stash.go`: `ListStashes` (`stash list` with NUL fields), push/apply/pop/drop by commit hash, `StashShow` (diff against `^1` plus `ls-tree` of `^3`).
  - `reflog.go`: `ListReflog` (`reflog show --date=unix` with NUL fields, newest 500), `CreateBranchAt` (full-hash and commit check, `branch --end-of-options`, no switch).
  - `reset.go`: `Reset` (`ResetSoft`/`Mixed`/`Keep`/`Hard`, `ErrPreviewStale` guard, refused when detached, unborn or mid-operation) and `ResetKeep`, its wrapper for Reflog. `revert.go`: `Revert` (`ErrPreviewStale` guard, shared `preflight`, merges refused, `revert --no-edit`).
  - `compare.go`: `Compare` (hashes pinned once, `merge-base`, `rev-list --left-right --count`, `diff --name-status -z` and `--numstat -z` joined by path; at most 5000 files) and `CompareDiff` (one file between the pinned hashes). Parsers: `parseNameStatus`, `parseNumstat`, `joinChanges`. `unpushed.go`: `Unpushed`, the same comparison of HEAD with its upstream, else the default base.
  - `worktree.go`: `ListWorktrees` (`worktree list --porcelain`, parser `parseWorktrees`), `AddWorktree` and `PruneWorktrees`; `ResolveWorktreePath` is shared with the UI prompt. `worktree_remove.go`: `RemoveWorktree` (never forced) and the checks it runs on the target first (parser `parseIndexFlags`).
  - `filelog.go`: `FileLog` (`log --follow --name-status -z` of HEAD, each `FileCommit` carrying the file's path in that commit; parser `parseFileLog`), `FileDiffAt` (one commit's diff of the file) and `CommitFiles` (a commit's files, both against the first parent). `blame.go`: `Blame` (`blame --porcelain`, parser `parseBlame`; `ErrBinaryBlame`).
  - `hunks.go`: `ParsePatch` (one file's diff into `Patch`/`Hunk`, cut by the `@@` counts) and `StageHunk`/`UnstageHunk`/`DiscardHunk`, which feed git's own hunk text back to `git apply`, and `StageLines`/`UnstageLines`/`DiscardLines`, which first trim the hunk to the selected lines (`Patch.Lines`).
  - `integrate.go`: `Integration`, the merge/rebase preview (`rev-parse` of HEAD and the target, `rev-list --left-right --count`, commits already on the upstream), and `Merge`/`Rebase` against it plus the `preflight` they share with cherry-pick and revert.
  - `irebase.go`: the interactive rebase plan (`RebaseStep`, `Validate`, `FirstChanged`, `todoText`). `irebase_scan.go`: `RebaseScan` (the range, pushed commits) and `CommitMessage`. `irebase_comment.go`: the comment character that keeps message lines. `irebase_run.go`: `InteractiveRebase` and its files under the git directory. `irebase_clobber.go`: the refusal to destroy untracked or ignored files.
  - `fixup.go`: `FixupScan`, `Fixup` (commit the staged changes as `fixup!` and rebase it behind its target).
  - `operation.go`: `Continue`, `Skip` and `Abort` of the merge, rebase, cherry-pick or revert in progress.
  - `cherrypick.go`: `CherryCandidates` (`log --cherry-pick --right-only --no-merges --reverse`, capped at 200, returns the HEAD hash it scanned against) and `CherryPick` (full-hash check, `ErrPreviewStale` guard, shared `preflight`, `cherry-pick --end-of-options <hashes>`).
  - `tags.go`: `ListTags` (`for-each-ref refs/tags` with NUL fields, parser `parseTags`; `Target` is the peeled commit), `TagMessage`, `ValidateTagName`, `CreateTag` (`tag -a -F -`, never `-f`), `DeleteTag`, `LatestTag` (`describe --tags --abbrev=0`), and the remote ops `PushTag`, `PushAllTags`, `DeleteRemoteTag`.
  - `base.go`: `DefaultBase` and `MergedInto` (parsers `parseRefList`, `parseRefHashes`).
  - `cleanup.go`: `CleanupCandidates` (merged, squash/rebase-merged, gone) and `DeleteBranches` (re-checks each hash). `squash.go`: the squash/rebase-merge check via `git cherry` and `patch-id` (parsers `parseCherry`, `parsePatchIDs`).
  - `resolve.go`: `Resolve` (take one side of a conflict; stages from `ls-files -u -z`, parser `parseUnmergedStages`) and `EditorCmd` (the editor command, built but not run).
  - `branch_actions.go`: switch/create/rename/delete branch (delete returns the hash it removed) and `CheckoutDetached`. Every user-supplied branch name goes through `ValidateBranchName`.
  - `stage.go`: stage/unstage/discard and commit/amend, and `LineCounts` (`diff --numstat -z`, staged and unstaged, keyed by path; the Status rows' `+N −N`; `statusMsg.counts`). `remote.go`: fetch, pull `--ff-only`, `Push`/`PushTo` (`ErrAmbiguousRemote`; they return what was sent). `push.go`: the `push --porcelain` parser, `PushRejectedError` and the summaries. `push_target.go`: where a branch pushes (`pushDest`) and `pushArgs`. `force.go`: `ForcePreview`/`ForcePush`, `SetUpstream`/`UnsetUpstream` and `DeleteRemoteBranch` (leased; refspecs checked by `checkTracking`).
- `internal/forge`: the only place that talks to GitHub (ADR 0037).
  - `forge.go`: `Client`, which runs `gh` in the repository root with prompts off, and `ErrUnavailable`. `prs.go`: `ListPRs` (`gh pr list --json`, parser `parsePRs`, one `PR` per head branch). `open.go`: `OpenURL` (https only, in the OS's browser).
- `internal/ui`: Bubble Tea models.
  - `app.go`: the `App` root model, `New`, and `update`, which only routes each message to an `on…` handler. Shared machinery around it, one concern per file:
    - `keys.go`: key bindings and `handleKey` (global keys, then the active view's).
    - `load.go`: `refresh` and the `on…` handlers for its results.
    - `autorefresh.go`: the tick, poll and focus handlers (`App.auto`).
    - `detail.go`: the right-hand viewport, `syncDetail`/`dropDetail` and `onDetail`.
    - `ops.go`: `mutate`/`mutateInfo`/`mutateDeleting`, the busy lock, `onOpDone`, `errLine`.
    - `modal.go`: confirm, prompt, editor, checklist and single-choice dialogs. A confirm is described by a `confirmSpec` and opened with `confirmDialog`. `dialog.go`: the dialog frame (`dialogFrame`) and the body blocks of a confirm (`dialogBody`, ADR 0034).
    - `palette.go`: the command palette (`App.pal`). `palette_actions.go`: its action registry and availability checks. `fuzzy.go`: its matcher. `keymsg.go`: the key press for a binding's name.
    - `mouse.go`: hit-testing and what a click or the wheel does (`App.mouse`).
    - `render.go`: `View`, layout, panes (titles on the top border, inner padding) and empty states. `overlay.go`: `dimmed` and `overlay`, which draw dialogs over the dimmed panes. `header.go`: tabs and repository summary. `footer.go`: the one bottom line and its key hints. `help.go`: the scrolling `?` overlay.
  - `hunks.go`: hunk mode of the Status diff pane (`hunkState`, kept in `statusView.hunk`: selection, line mode, gutter, keys, refusals).
  - `integrate.go`: merge/rebase preflight and preview confirm (`m`/`b`), continue/skip (`C`/`S`), and the in-progress banner.
  - `resolve.go`: conflicted files in Status: `sideText` and the `O`/`T` confirm, and the `e` editor round trip.
  - `remote.go`: the `u` prompt, deleting a branch on its remote, and `P` with its remote picker and the rebase offer after a rejection (`branchesView.rebaseOnto`). `force.go`: the `F` preview and confirm. `commit.go`: the `c`/`A` editor, its summary card and staged rows (`stagedRows`, ADR 0029), and the draft (`statusView.draft`).
  - `irebase.go`: the interactive rebase view (`viewRebase`, `App.rb`) and its keys; `irebase_reword.go`: the message editor; `irebase_confirm.go`: the `enter` confirm.
  - `fixup.go`: `M` in Status: refusal, the keys of the view's fixup mode, and the confirm.
  - `cherrypick.go`: the `K` scan, checklist rows and confirm.
  - `logsearch.go`: `ctrl+f` in Log: the search prompt and `parseLogQuery`. The search is a mode of the Log load (`logView.query`, `loadLog`/`onLog`), not a view of its own.
  - `logactions.go`: `V`/`K`/`R`/`o` in Log: refusals, confirm texts and the reset mode choice.
  - `cleanup.go`: the `c` scan, checklist rows and the delete confirm.
  - `reflog.go`: the Reflog view, the session's deleted-branch list (`reflogView.deleted`) and the `n`/`R` actions.
  - `worktrees.go`: the Worktrees view, its `d`/`c` actions and the `w` prompt of the Branches view.
  - `tags.go`: the Tags view (`viewTags`, `App.tg`), its `n`/`d`/`D`/`P` actions, `openTagCreate` (shared with `t` in Log and Branches) and `withRemote`.
  - `compare.go`: the Compare view (`viewCompare`, `App.cv`), `loadCompare`/`onCompare` and its keys.
  - `filelog.go`: the File history view (`viewFileLog`, `App.fl`), its entry points (`startFileLog`, `pickCommitFile` for `L` in Log) and keys. `blame.go`: its blame mode (`fileLogView.blame`), `blameRows` and the `enter`/`,` navigation.
  - `branches.go` (home), `status.go`, `log.go`, `stash.go`: per-view state, rendering and keys. `branch_actions.go` holds the Branches view's switch/delete flows; `stash.go` also the "stash and switch" offer (`stashView.offer`). `list.go` is the shared filterable list; `columns.go` lays out its rows. `branch_rows.go` draws the Branches list with its headings.
  - `components/`: confirm modal (`Dialog`, `Kind`), checklist, single choice (`Choice`), one-line prompt, commit-message editor. All are styled through `Theme` and framed by `Theme.Frame`, which `ui` provides; bodies and the editor's header and footer rows arrive already styled by `ui`.
  - `keys.go`, `styles.go` (glyphs, token classes), `theme.go` (palettes, styles, `SetTheme`), `msgs.go`, `text.go` (sanitizing).

## Screen layout
Top to bottom: the header, the in-progress banner when there is one, two bordered panes, and the footer. `geometry()` gives the panes `height-2` rows (one less with a banner) and `layout()` gives lists and viewports two fewer, for the borders. Each pane is padded one column inside its border; bodies are sized with `paneInner(w)`. On Branches the list is sized to its rows (`branchesView.prefWidth`, clamped to [28, width/2]); other views use 2/5. When the list is empty, `geometry()` gives it the whole width and the detail pane is not drawn. `render()` builds the panes first, then a modal, the palette or help is composited on top of the dimmed panes (ADR 0024). A confirm is 40 to 90 columns wide, following its content, and cuts its lists to the body height (ADR 0034). The footer puts the busy, error or info message on the left and the hints on the right; a message wider than half the screen takes the whole line.

## Mouse (M28)
See [ADR 0023](decisions/0023-mouse-support.md). While `App.mouse` is on, `View` asks for `MouseModeCellMotion`.
```
MouseClickMsg / MouseWheelMsg -> handleMouse (mouse.go) -> nothing under a dialog or the palette
  tab click -> tabAt -> handleKey("1".."7")      list click -> listModel.clickRow -> syncDetail
  double click -> handleKey("enter")             wheel -> listModel.step or a viewport
```
Hit-testing is computed from `geometry()`, the view's list heading and the header's rendered tabs on each event. A change to the screen layout must keep `bodyRow`, `clickList` and `tabAt` in step.

## Command palette (M27)
See [ADR 0022](decisions/0022-command-palette.md). `actions()` names the keys of the current view plus the global ones; `enter` closes the palette and calls `handleKey` with `keyMsg` of the action's key, so no action logic is copied. A new or renamed key must be updated in the registry too (tests check it against `helpText`). `settlePalette` runs after every message: it recomputes availability and drops a dialog that finished loading underneath. Auto-refresh waits while the palette is open.

## Message flow
```
key press -> view returns tea.Cmd -> internal/git call (off the UI goroutine, with a timeout)
          -> branchesMsg / statusMsg / logMsg / stashMsg / reflogMsg / worktreesMsg / compareMsg / fileLogMsg / commitFilesMsg / blameMsg / detailMsg / opDoneMsg / integrateMsg / rebaseScanMsg / rebaseMessageMsg / cleanupMsg / editorReadyMsg / editorDoneMsg -> root Update
          -> after any mutation (success or failure): refresh (branches + status + log + stashes + reflog + worktrees)
          -> on error: first lines of stderr shown in the footer
```
- Pull requests are loaded apart from the refresh (`loadPRs` -> `prsMsg`, in `load.go`): at startup, on `r` and after fetch, pull and push. A failure shows no error.
- Refresh results carry a sequence number; results from an older refresh are dropped. Detail results carry a request key and are dropped if the selection moved on.
- One mutating op at a time: while `busy` is set, further mutating keys are refused (not queued). Fetch/pull/push show a spinner and the UI stays responsive.
- Changes made outside branchy are noticed by a 2s tick (`autorefresh.go`, M26, [ADR 0021](decisions/0021-auto-refresh.md)): `tick -> poll Cmd (git.Fingerprint of .git state and listed files; git status every 5s in a focused Status view) -> pollMsg -> refresh if anything differs -> next tick`. Regaining terminal focus refreshes at once. Neither happens under a dialog, help, the interactive rebase view, a running operation or a refresh still loading.
- Quitting cancels the app context, which terminates running git processes (SIGTERM, then SIGKILL). A superseded detail load is cancelled when a new one starts.
- All text from git (paths, branch names, subjects, diffs, errors) is sanitized before display: control characters and bidi overrides become `?`.

## Views
| Key | View | Left pane | Right pane |
|---|---|---|---|
| 1 | Branches (home) | local and remote branches under headings, ahead/behind, last commit | commits in `HEAD..branch`, else recent log |
| 2 | Status | conflicted / staged / unstaged / untracked files, then files of unpushed commits (read-only) | diff of selected file |
| 3 | Log | commit graph of HEAD or all refs, with ref chips (newest 500) | `git show --stat` + patch |
| 4 | Stash | stashes, newest first | diff of the stash + its untracked files |
| 5 | Reflog | branches deleted this session, then HEAD's reflog (newest 500) | `git show --stat` + patch |
| 6 | Worktrees | main worktree, then linked ones | path, HEAD and recent commits |
| `v` on a branch | Compare | files the branch changes against its base, with a summary header | diff of the selected file |
| `L` on a file or Log commit | File history | commits of HEAD that touched the file | what the selected commit did to it |
| `B` in File history | Blame | the file, each line with its last commit (full width) | none |
| `i` on the current branch | Interactive rebase | its commits since the base, with the action for each | the selected commit |
| `M` in Status | Fix staged changes into… | the same commits, to pick one | the selected commit |

Merge/rebase conflicts are detected from status and shown as a banner. Files are resolved with `O`/`T`, or in an editor (`e`) and then staged with `space`; the merge, rebase, cherry-pick or revert is then finished with `C` (or a rebase, cherry-pick or revert commit skipped with `S`) inside the app.

## Merge and rebase (M9)
See [ADR 0006](decisions/0006-merge-rebase-flow.md). `m`/`b` run `integrateRefusal` on the loaded state, then a Cmd (`busy = "checking merge"`) re-reads `Status` and `InProgress`, repeats the refusal on fresh state and computes `git.Integration`. Update gets `integrateMsg` and shows the refusal, "already up to date", or a confirm built by `previewText`. On yes, `a.mutate` runs `Merge`/`Rebase` with the preview; the git layer refuses a ref outside `refs/heads/`/`refs/remotes/`, tracked changes, and a HEAD or target that moved since the preview. `C`/`S` check `continueRefusal`/`skipRefusal` on loaded state and run `Continue`/`Skip`, which re-check the operation in progress. The refusal, preview and banner texts are pure functions with table tests.

## Interactive rebase (M17)
See [ADR 0014](decisions/0014-interactive-rebase.md). `i` runs `integrateRefusal` on the loaded state, then a Cmd that repeats it on fresh state and runs `RebaseScan`; `rebaseScanMsg` opens `viewRebase`. `rebaseKey` runs before the global keys in `handleKey`. The plan lives only in `App.rb` and is discarded when the view is left (`leaveRebase` also bumps `seq`, dropping a late `rebaseMessageMsg`). `enter` runs `RebaseScan.Validate`, then a destructive confirm that runs `InteractiveRebase` through `a.mutate`. The view stays while it runs (`rb.running`); `finishRebase` returns to Branches on success or a `*git.RebaseStoppedError`, and keeps the plan on any other error.

## Fixup (M18)
See [ADR 0015](decisions/0015-fixup.md). `M` runs `fixupRefusal` on the loaded state, then the same scan Cmd as `i` (`scanCommits`); `rebaseScanMsg.fixup` opens `viewRebase` with `rb.fixup` set, and `rebaseKey` hands every key to `fixupKey`. `enter` shows `fixupConfirmText` and runs `Fixup` through `a.mutate`; `finishRebase` returns to Status whatever the outcome.

## Remote branches (M16)
See [ADR 0013](decisions/0013-remote-branches.md). `d` on a remote branch confirms and runs `DeleteRemoteBranch`; `u` opens a prompt validated against the loaded branches and runs `SetUpstream`/`UnsetUpstream` (`branchesMsg` carries the remote names for the prefill). `P` sets `branchesView.askRemote`; if its `opDoneMsg` is an `*git.AmbiguousRemoteError`, `onOpDone` opens a prompt that runs `PushTo`. All of it goes through `a.mutate`.

## Conflict resolution (M15)
See [ADR 0012](decisions/0012-conflict-resolution.md). `O`/`T` on a conflict row open a destructive confirm that runs `a.mutate`: it re-reads `InProgress` and then calls `Resolve`, which re-reads the file's stages. `e` is the one flow that leaves the TUI:
```
e -> Cmd: git.EditorCmd -> editorReadyMsg -> tea.ExecProcess (TUI suspended)
  -> editorDoneMsg -> drop the diff on screen, refresh
```
`busy` stays set from the key press until `editorDoneMsg`. If the app context was cancelled meanwhile (an interrupt typed while a line-mode editor waited), it quits.

## Worktrees (M14)
See [ADR 0011](decisions/0011-worktrees.md). `Branch.Worktree` (from the branch listing itself) drives the `wt` tag and the up-front refusals (`refuseElsewhere`). Every refresh also lists the worktrees (`worktreesMsg`, which can carry a partial list plus an error). `w` opens a prompt and runs `AddWorktree`; `d` and `c` in view `6` refuse on loaded state, confirm, and run `RemoveWorktree`/`PruneWorktrees` through `a.mutate`. `RemoveWorktree` re-reads the list, compares it with what was confirmed and inspects the target directory before git removes it; `PruneWorktrees` compares the set of missing worktrees. When the header doesn't fit, inactive tabs shrink to their numbers.

## Branch compare (M13)
See [ADR 0010](decisions/0010-branch-compare.md). `v` opens `viewCompare` and `loadCompare` runs `git.Compare` in a Cmd. Its `compareMsg` carries `seq`, base and target and is dropped if any of them no longer match `App.cv`, or if the view was left (`leaveCompare` bumps `seq`). `refresh()` reloads the comparison only while the view is open and keeps the old result on screen until the new one arrives; `t` and a fresh `v` clear it first. The detail pane runs `CompareDiff` with the pinned hashes of the loaded `Comparison`, so a moving ref can't make the list and a diff disagree.

## File history and blame (M40)
See [ADR 0035](decisions/0035-file-history.md). `L` calls `startFileLog(path, back)`, which opens `viewFileLog` and runs `FileLog` in a Cmd; `esc` returns to `back`. In Log, `pickCommitFile` first runs `CommitFiles` (`commitFilesMsg`) and opens a `components.Choice` when the commit changed several files. The detail pane runs `FileDiffAt`. `refresh()` reloads the history only while the view is open.
```
B / , -> loadBlame: Cmd runs git.Blame and draws the rows (blameRows) -> blameMsg -> onBlame turns blame mode on
```
Blame mode is a second list in the same view (`App.list()` returns whichever is showing), and `geometry()` gives it the whole width. It turns on only when a load succeeds, so a failed one leaves the screen as it was. `fileLogMsg` and `blameMsg` carry their own generation and `commitFilesMsg` carries `logView.filesSeq`; `leaveFileLog`/`leaveBlame` bump them so late answers are dropped.

## Reflog (M12)
See [ADR 0009](decisions/0009-reflog-recovery.md). Every refresh also reads HEAD's reflog (`reflogMsg`). `a.rl.deleted` (newest first, at most 50) is filled from `opDoneMsg.deleted`: `DeleteBranch` and `DeleteBranches` return the full hash of what they really deleted (the latter even when it fails partway), and the `d`/`D` and `c` flows run through `a.mutateDeleting`. The list lives in memory only; nothing is written to `.git`. The view puts those rows above the reflog entries. `n` opens a prompt (prefilled with the old name for a deleted row) and runs `CreateBranchAt`. `R` refuses on loaded state (busy, deleted row, operation in progress, detached, unborn, already there), then opens a destructive confirm that captures the branch and the newest reflog hash as HEAD; `ResetKeep` refuses if HEAD is no longer that commit or another branch is checked out.

## Cherry-pick (M11)
See [ADR 0008](decisions/0008-cherry-pick.md). `K` runs `pickRefusal` on the loaded state (the current branch, then the `integrateRefusal` rules), sets `busy = "scanning commits"`, and a Cmd re-reads `Status` and `InProgress`, repeats the refusal on fresh state and runs `CherryCandidates`. `pickMsg` opens a `components.Checklist` of the commits (all unticked), or says "nothing to pick from X". Accepting it opens a non-destructive confirm that runs one `a.mutate` calling `CherryPick` with the ticked hashes (oldest first) and the HEAD hash from the scan; the git layer refuses if HEAD moved. `C`/`S`/`X` handle a cherry-pick like a rebase.

## Log commit actions (M38)
See [ADR 0033](decisions/0033-log-commit-actions.md). `V`/`K`/`R`/`o` refuse on loaded state, open a dialog and run through `a.mutate`, calling `Revert`, `CherryPick` (with one hash), `Reset` or `CheckoutDetached`. The HEAD passed as `wantHead` is the row carrying the HEAD ref (`logView.head`), captured when the first dialog opens. `R` opens a `components.Choice` (`modal.choice`, `acceptChoice`), whose pick opens the confirm.

## Branch cleanup (M10)
See [ADR 0007](decisions/0007-branch-cleanup.md). Every refresh also reads `DefaultBase` and `MergedInto` (one `for-each-ref --merged` call) for the `merged` tag; if that fails the list still shows. `c` sets `busy = "scanning branches"` and a Cmd re-reads the branches and runs `CleanupCandidates`; `cleanupMsg` opens a `components.Checklist` (no candidates: "nothing to clean up"). Accepting it opens a destructive confirm that runs one `a.mutate` calling `DeleteBranches` with the ticked candidates. The modal carries the checklist and an `acceptSel` callback instead of `accept`.

## Hunk staging (M8)
See [ADR 0005](decisions/0005-hunk-staging.md). A detail loader returns `detailResult{text, diff, patch}`; the Status loader parses the diff into a `git.Patch` inside the Cmd, and `detailMsg` carries it with the sanitized, capped text. `a.st.hunk.patch` is only set while it matches what the right pane shows (nil while loading and after any mutation). Hunk keys act on the selected hunk (`a.st.hunk.sel`); Update only moves the marks (`detail.paint`: the hunk, and in line mode the selected lines, [ADR 0030](decisions/0030-line-staging.md)). Everything mutating goes through `a.mutate`, and `git apply` is atomic, so a stale diff is refused, never half-applied.

## Detail pane: load, then render (M20)
The right pane is filled in two steps. The loader Cmd runs git once and returns a `detailResult` (`detailMsg`); `App` keeps it in `detail.cache` and starts a render Cmd that draws it for the pane's width, unified or side by side as `App.splitAt` says (`drawDetail` → `renderedMsg`). A change of width debounces (`resizeSettledMsg`) and runs only the render step, as does `|`; the old rows stay meanwhile. A render whose key, load generation, width or diff mode is no longer current is dropped, and a load dropped after a mutation is never drawn again.

`renderDiff` (`diffview.go`, row layout in `diffrows.go`, header bar in `diffhead.go`, changed words in `worddiff.go`; the Cmds are in `detail_load.go`) returns `rows` and `rowOf`, the row of every source line. Hunk mode maps `Hunk.Start` through `rowOf`. With `split` ([ADR 0032](decisions/0032-side-by-side-diff.md)) hunks are laid out by `diffsplit.go`, where a `-`/`+` pair shares a row, so `rowOf` does not always rise. Commit, branch, worktree and stash headers are drawn by `kvBlock` (`kv.go`); the commit one (`commit_head.go`, shared by Log, Reflog and Rebase) is filled by `git.CommitInfo`, while `git.Show` returns only the stat and patch.

Syntax colors (M24, [ADR 0018](decisions/0018-syntax-highlighting.md)) come from `syntax.go`, which turns a hunk into byte spans with `github.com/alecthomas/chroma/v2` (the one dependency outside Charm, used only for lexing). `paintSpans` (`diffrows.go`) merges them with the changed words.

## Log graph (M21)
See [ADR 0020](decisions/0020-log-graph.md). `loadLog` runs `ListGraph` in a Cmd, on every refresh and on `a`. `logMsg` carries `logView.seq`, its own generation, so `a` doesn't drop the rest of a refresh still running. Rows that only join lanes are `listModel.skip` rows.

## Log redesign (M30)
See [ADR 0025](decisions/0025-log-redesign.md). `logView.set` builds `logRow`s (`git.GraphRow` + box-drawing `glyphs` from `boxGraph` in `graphglyph.go`, or a `day` separator with a `dayMark` id). `GraphRow.Parents` (from `%P`) picks the commit dot. Pill chips come from `refChip`/`refChipsFit` and the `styleChip*` styles.

## Branches redesign (M31)
See [ADR 0026](decisions/0026-branches-redesign.md). The branch detail is drawn entirely by `detailResult.head` (`branchHead` card with `trackBar` and a `changed` row from `git.Compare`, then `branchCommits`), with `text` empty so the styles survive `prepareDetail`. A failed Compare only hides the stat row.

## Secondary views redesign (M36)
See [ADR 0031](decisions/0031-secondary-redesign.md). `stashView` and `reflogView` hold their own `rows`, with `day` separators placed by `dayBreaks` (`render.go`) and skipped through `listModel.skip`; list positions index `rows`, never the git slice. Reflog actions are colored text from `actionLabel`. The worktree and tag details are drawn entirely by `detailResult.head`: a card (`worktreeSummary`, `tagHead`), then `branchCommits`.

## Stash (M7)
See [ADR 0004](decisions/0004-stash-view.md). Stashes are addressed by commit hash; the UI never passes `stash@{N}`. `s` (Status and Stash views) asks for an optional message and stashes everything including untracked files. If a branch switch from the Branches view fails while the loaded status is dirty, `opDoneMsg` handling offers "Stash and switch" (`App.offer`); it runs stash then switch as one mutation and never pops.
