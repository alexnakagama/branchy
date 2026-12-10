# Roadmap

Status: M0–M19 are implemented. Remaining TODO(verify): the minimum git version has been tested only on git 2.56.

Each milestone ends green on `gofmt -l . && go vet ./... && go test ./...`.

## M0: Scaffold
`go.mod` (Go 1.27, module `github.com/alexnakagama/branchy`, Charm v2 per ADR 0003), `cmd/branchy` with `-C`, repo-root detection, empty root model that quits on `q`.

## M1: Branches view (home)
- `internal/git/runner.go` (+ tests against a temp repo).
- `branches.go`: `for-each-ref` parser (name, short hash, upstream, ahead/behind via `%(upstream:track)`, date, subject, HEAD marker), fixture tests.
- `log.go`: `HEAD..branch` listing.
- UI: list + detail panes, navigation keys, error line.

## M2: Branch actions
Checkout, create, rename, delete, with the confirm modal and one-prompt component. Integration tests per action.

## M3: Status and staging
`status --porcelain=v2 -z --branch` parser, diff viewport, stage/unstage/discard, conflict banner.

## M4: Commit
Commit-message modal, `git commit -F -`, amend.

## M5: Log view
Commit list, `git show` detail.

## M6: Remote ops and merge/rebase
Fetch/pull/push with spinner, one mutating op at a time, merge/rebase with confirm.

## M7: Stash (implemented, see [ADR 0004](decisions/0004-stash-view.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first.

1. **Git layer, `internal/git/stash.go`.**
   - `Stash{Hash, Short, Branch, Message, Date}` from `stash list --format=%H%x00%h%x00%at%x00%gs%x00`, parsed with `splitFields` by `parseStashes`. The subject forms are `On <branch>: <msg>` and `WIP on <branch>: <sha> <subject>`, including `(no branch)`.
   - `ListStashes`, `StashPush(ctx, message)` (`-u`, message via `-m`), `StashApply`, `StashPop` (both `--index`), `StashDrop`, `StashShow(ctx, hash)`.
   - Hash validated with `hashRe` and matched exactly against the full stash hashes; apply/pop run on the commit hash itself and drop resolves the index right before use (ADR 0004 rule 1). `stash` subcommands get no `--end-of-options` (support in git 2.30 is unverified); a validated hex string can't be an option.
   - `StashPush` runs with `GIT_LITERAL_PATHSPECS` off: with it on, `stash -u` keeps the untracked files in the work tree.
   - Message: single line, no control characters, at most 200 chars; it is the value of `-m`, so a leading `-` is safe.
   - "Nothing to stash" is detected by comparing `refs/stash` before and after the push, not by matching git's English output.
   - Unborn repo: error "stash needs at least one commit".
   - Tests: parser fixtures (empty, both subject forms, detached, unicode); integration tests for push/list/apply/pop/drop, untracked files, nothing to stash, a pop conflict that keeps the stash, a stale hash that is refused, and a message starting with `-`.
2. **UI plumbing.** `stashMsg{seq, stashes, err}`, a fourth command in `refresh()` carrying the same `seq`, `viewStash`, key `4`.
3. **Stash view, `internal/ui/stash.go`.** Modelled on `log.go`: shared `listModel` on the left, `stashDetail()` feeding `syncDetail` on the right. All text goes through `sanitize`. Empty state "No stashes."
4. **Actions and keys.** In the stash view, `enter` applies, `o` pops, `d` drops (confirm, default focus Cancel). `s` (Status and Stash views) opens the one-line prompt for an optional message, then stashes. Everything goes through `a.mutate`. The header shows the stash count.
5. **Stash and switch.** When a branch switch fails and the already-loaded status is dirty, offer a confirm "Stash changes and switch?". It runs push then switch as one `mutate`. If the switch still fails the stash stays and the message says so; it never auto-pops. Do not detect "dirty" by matching git's error text.
6. **Tests and docs.** UI flow tests (key `4`, `s` prompt, drop defaults to Cancel, second mutation refused while busy, a conflicted pop shows the conflict banner). Update `keys.md`, `architecture.md`, `conventions.md`, move this section's status to implemented, then run the code reviewer and fix its findings.

Out of scope for M7: `stash branch`, stashing selected paths, `--keep-index`, renaming a stash.

## M8: Hunk staging (implemented, see [ADR 0005](decisions/0005-hunk-staging.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first.

1. **Git layer, `internal/git/hunks.go`.**
   - `Patch{Header []string, Hunks []Hunk, Plain bool}` and `Hunk{OldStart, OldLines, NewStart, NewLines int, Lines []string, Start int}`. `Start` is the hunk's line index in the diff text.
   - `ParsePatch(diff)` reads one file's unified diff:
     - `\ No newline at end of file` stays attached to its hunk.
     - An empty line inside a hunk is a blank context line.
     - `Plain` is false for binary, new, deleted, rename, copy and mode-only headers.
   - `Patch.One(i)` returns the header plus hunk `i`, newline-terminated.
   - `StageHunk`, `UnstageHunk`, `DiscardHunk(ctx, p, i)` run `apply [--cached] [--reverse] --whitespace=nowarn -` with `One(i)` on stdin. They refuse non-plain patches and an out-of-range `i`.
   - `StageHunk` first runs `apply --reverse --check` against the work tree: `apply --cached` only looks at the index, so without it a hunk edited away in the work tree since the diff was read would still be staged.
   - Hunk lines are cut by the counts in the `@@` header, not by prefix, so a content line like `--- x` or `diff --git` can't end a hunk. `Patch.Reason` says why a patch is not plain; `index` lines for symlinks (120000) and submodules (160000) are not plain either.
   - `FileDiff` gets `-U3 --src-prefix=a/ --dst-prefix=b/ --no-relative` (ADR 0005 rule 3).
   - Tests:
     - Parser fixtures: one hunk, several hunks, the no-newline marker, a blank context line, CRLF, a quoted or unicode path, and each non-plain header.
     - Integration tests: staging hunk 2 of 3 leaves hunks 1 and 3 unstaged; unstage and discard one hunk; a stale patch is refused after the file is edited and the index is unchanged; it still works with `diff.noprefix=true` and `diff.context=0` set; a non-plain patch is refused.
2. **UI plumbing.**
   - `detailLoader` returns `detailResult{text, diff, patch *git.Patch}`, and `detailMsg` carries the patch. Parsing happens in the Cmd.
   - `App` keeps the patch, `hunkSel` and `hunkFile` (section + path, without the status letters, so staging one hunk keeps the selection). `hunkSel` resets when another file or section is selected and is clamped otherwise, so the next hunk takes the selected one's place.
   - `App.patch` is nil while a diff loads and after any mutation, so a hunk action only ever uses the diff that is on screen.
3. **Hunk mode in the Status diff pane** (reached with `tab`).
   - `n`/`N` move to the next or previous hunk and scroll to it; `j`/`k` still scroll.
   - `space` stages the hunk, or unstages it in the staged section.
   - `x` discards it, unstaged only. The confirm reads "Discard hunk 2/5 of <path>?" and defaults to Cancel.
   - The selected hunk gets a `▌` gutter and the pane title shows "hunk 2/5". Lines are pre-split in the loader, so Update only moves the gutter.
   - Everything goes through `a.mutate`. Refusals (ADR 0005 rule 4) set the error line.
4. **Tests and docs.**
   - UI flow tests: `n` moves the selection and updates the title; `space` stages and the selection survives the refresh; `x` defaults to Cancel; a second mutation is refused while busy; an untracked file is refused.
   - Update `keys.md`, `architecture.md` and `conventions.md`, and mark this section implemented. Then run the code reviewer and fix its findings.

Out of scope for M8: splitting hunks, line-level selection, hunks for untracked files, editing a patch.

## M9: Merge and rebase flow (implemented, see [ADR 0006](decisions/0006-merge-rebase-flow.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first. The detailed plan is [plans/merge-rebase.md](plans/merge-rebase.md).

1. **Git layer, preview: `internal/git/integrate.go`.**
   - `Integration{Head, Target, Incoming, Outgoing, Replayed, Pushed}` from `rev-parse` (both full hashes), `rev-list --left-right --count <head>...<target>` (parsed by `parseLeftRight`), `rev-list --count --no-merges --cherry-pick --left-only` (what a rebase replays) and, when HEAD has an upstream, `rev-list --count <head> ^<target> ^<upstream>`.
   - Tests: `parseLeftRight` fixtures; temp-repo cases for fast-forward, diverged, up to date, a remote-tracking target, pushed commits against a bare remote, and no upstream.
2. **Git layer, guarded mutations.**
   - `Merge(ctx, b, want)` / `Rebase(ctx, b, want)` refuse a ref outside `refs/heads/` and `refs/remotes/`, re-resolve HEAD and the ref, and refuse if either moved since `want` (ADR 0006 rule 1).
   - `Continue(ctx, op)` runs `merge --continue` / `rebase --continue`; `Skip(ctx)` runs `rebase --skip`. Both re-check `InProgress` first.
   - Tests: fast-forward, merge commit, conflict then continue, stale preview, bad ref, rebase conflict then continue or skip, and the refusals.
3. **UI, preflight and preview confirm** (`internal/ui/integrate.go`).
   - `m`/`b` run `integrateRefusal` on the loaded state, then a Cmd re-reads status and the operation in progress, repeats it on fresh state and computes the preview (`integrateMsg`).
   - Update shows the refusal, "already up to date", or a confirm built by `previewText`. The rebase confirm is destructive only when it rewrites commits.
4. **UI, `C` continue and `S` skip.** Global keys next to `X`. `continueRefusal`/`skipRefusal` on the loaded state; `S` asks first (default Cancel). The banner names `C`/`S`/`X` and says whether conflicts remain.
5. **Tests and docs.** UI flow tests for the preview, the refusals, conflict then continue and conflict then skip. Update `keys.md`, `architecture.md` and `conventions.md`, mark this section implemented, then run the code reviewer and fix its findings.

Out of scope for M9: continuing a cherry-pick, revert or `am`; interactive rebase; rebasing the selected branch onto HEAD; merge strategy options; "stash and merge".

## M10: Branch cleanup (implemented, see [ADR 0007](decisions/0007-branch-cleanup.md))
Build in this order; each step ends green on the verify command, and parsers get fixture tests first. The detailed plan is [plans/archive/branch-cleanup.md](plans/archive/branch-cleanup.md).

1. **Git layer, `internal/git/cleanup.go`.**
   - `DefaultBase`, `MergedInto` (one `for-each-ref --merged` call), `CleanupCandidates` (merged, squash/rebase-merged by `git cherry` and patch-ids, gone) and `DeleteBranches` (re-checks each hash before `branch -D`).
   - Parsers `parseRefList`, `parseRefHashes`, `parseCherry`, `parsePatchIDs` have fixture tests; the rest run against temp repos (true merge, single and multi-commit squash, rebase-merge, gone, `diff.noprefix`).
2. **Branches view.** `merged` tag in dim style for local branches that are merged into the base, except the current branch and the base's twin; the detail names the base.
3. **`components.Checklist`.** Modal with `j`/`k`, `space`, `a`, `enter` (refused with nothing ticked) and `esc`.
4. **`c` flow.** Scan in a Cmd (spinner), checklist (merged pre-ticked, gone-unmerged unticked and red), destructive confirm that defaults to Cancel, one `a.mutate`.
5. **Tests and docs.** UI flow tests; update `keys.md`, `architecture.md`, `conventions.md`, mark this section implemented, then run the code reviewer and fix its findings.

Out of scope for M10: deleting remote branches, deleting branches by age, parallel scanning, per-branch "why is this a candidate" detail beyond the reason in the list.

## M11: Cherry-pick (implemented, see [ADR 0008](decisions/0008-cherry-pick.md))
The detailed plan is [plans/archive/cherry-pick.md](plans/archive/cherry-pick.md).

`K` on a branch lists its commits that HEAD lacks, you tick some, confirm, and they are cherry-picked onto HEAD oldest first. Conflicts use `C`/`S`/`X`.

Out of scope for M11: `-x`, `-m` for merge commits, picking from the log view, revert, continuing an `am` session.

## M12: Reflog view and recovery (implemented, see [ADR 0009](decisions/0009-reflog-recovery.md))
The detailed plan is [plans/archive/reflog.md](plans/archive/reflog.md).

View `5` lists HEAD's reflog and the branches deleted this session. `n` creates a branch at an entry without switching; `R` resets the current branch to it with `reset --keep`, after a confirm.

Out of scope for M12: a branch's own reflog, persisting the deleted list, `reset --hard`, expiring the reflog.

## M13: Branch compare (implemented, see [ADR 0010](decisions/0010-branch-compare.md))
The detailed plan is [plans/archive/branch-compare.md](plans/archive/branch-compare.md).

`v` on a branch lists the files it changes against the base (merge-base semantics) with each file's diff. `t` toggles the base between the default base and `HEAD`. Read-only.

Out of scope for M13: comparing two arbitrary branches, staging from the compare view, word diff, compare from Log.

## M14: Worktree support (implemented, see [ADR 0011](decisions/0011-worktrees.md))
The detailed plan is [plans/archive/worktrees.md](plans/archive/worktrees.md).

Branches checked out in another worktree carry a `wt` tag and can't be checked out or deleted. `w` creates a worktree for a branch; view `6` lists worktrees, removes clean ones and prunes stale entries.

Out of scope for M14: switching branchy into another worktree, lock/unlock, move, `--force` remove.

## M15: Conflict resolution (implemented, see [ADR 0012](decisions/0012-conflict-resolution.md))
In the Status view, on a conflicted file: `O` take ours, `T` take theirs (both confirm), `e` open in the editor, `space` mark resolved. Works for merge, rebase, cherry-pick and stash pop.

Out of scope for M15: picking individual conflict hunks, `git mergetool`, symlink and submodule conflicts, continuing automatically.

## M16: Remote branch management (implemented, see [ADR 0013](decisions/0013-remote-branches.md))
The detailed plan is [plans/archive/remote-branches.md](plans/archive/remote-branches.md).

In the Branches view: `u` sets or unsets the upstream, `P` asks which remote when there are several, and `d` on a remote branch deletes it on the remote, guarded by a lease.

Out of scope for M16: adding or removing remotes, a Remotes view, deleting remote branches in bulk, renaming a branch on the remote.

## M17: Interactive rebase (implemented, see [ADR 0014](decisions/0014-interactive-rebase.md))
The detailed plan is [plans/archive/interactive-rebase.md](plans/archive/interactive-rebase.md).

`i` on the current branch lists its commits since the base; reorder, squash, fixup, reword and drop them, then run it as one `git rebase -i` after a confirm.

Out of scope for M17: `edit` and splitting commits, rebasing merges, choosing another base.

## M18: Fix staged changes into an earlier commit (implemented, see [ADR 0015](decisions/0015-fixup.md))
The detailed plan is [plans/archive/fixup.md](plans/archive/fixup.md).

`M` in Status picks a commit of the current branch and folds the staged changes into it.

Out of scope for M18: picking the target automatically by blame (absorb), fixup with unstaged changes, `amend!`/`squash!`.

## M19: Visual polish (implemented)
The detailed plan is [plans/archive/visual-polish.md](plans/archive/visual-polish.md).

Pane titles on the borders, one footer with readable key hints, a scrolling help overlay, empty states, and list rows in columns with Nerd Font icons (`BRANCHY_ICONS=unicode` without such a font).

Out of scope for M19: richer detail panes, theming, and a `--graph` gutter in Log (needs a parser change).

## M20: Rich detail panes (implemented)
The detailed plan is [plans/archive/rich-detail.md](plans/archive/rich-detail.md).

Diffs with a line-number gutter, tinted lines, highlighted words and one header bar per file; structured headers for commits, branches, worktrees and stashes; resizing redraws without running git.

Out of scope for M20: side-by-side diffs, wrapping long lines. (Syntax highlighting moved to M24.)

## M21: Log graph (implemented, see [ADR 0020](decisions/0020-log-graph.md))
The detailed plan is [plans/archive/log-graph.md](plans/archive/log-graph.md).

Log draws git's `--graph` lanes with ref chips, switches between HEAD and all refs (`a`), copies a hash (`y`) and creates a branch at a commit (`n`).

Out of scope for M21: cherry-picking a single commit (`K`) and comparing it (`v`) from Log, box-drawing graph glyphs.

## M22: Commit and push UX (implemented, see [ADR 0016](decisions/0016-commit-push-ux.md))
The detailed plan is [plans/archive/commit-push-ux.md](plans/archive/commit-push-ux.md).

Push says what it sent and offers a rebase when the remote is ahead; force push lists what it overwrites; the commit editor shows the staged files and keeps drafts.

Out of scope for M22: saving drafts to disk, commit templates, pushing tags, force pushing a branch whose push target is not its upstream.

## M23: Committed, not pushed (implemented, see [ADR 0017](decisions/0017-unpushed-section.md))
Status lists the files of unpushed commits with their line counts and diffs, read-only.

## M24: Syntax highlighting (implemented, see [ADR 0018](decisions/0018-syntax-highlighting.md))
The detailed plan is [plans/archive/syntax-highlighting.md](plans/archive/syntax-highlighting.md).

Code tokens colored in every diff pane, keeping the line tints and changed words; `BRANCHY_SYNTAX=off` turns it off.

## M25: Adaptive theme (implemented, see [ADR 0019](decisions/0019-adaptive-theme.md))
The detailed plan is [plans/archive/adaptive-theme.md](plans/archive/adaptive-theme.md).

Dark or light colors to match the terminal, `BRANCHY_THEME` to override, and a usable monochrome UI with `NO_COLOR`.

Out of scope for M25: user-defined palettes, following a background change while running.

## M26: Auto-refresh (implemented, see [ADR 0021](decisions/0021-auto-refresh.md))
The detailed plan is [plans/archive/auto-refresh.md](plans/archive/auto-refresh.md).

Outside changes appear without `r`; `BRANCHY_AUTOREFRESH=off` turns it off.

Out of scope for M26: fsnotify, watching untracked directories recursively, a configurable interval.

## M27: Command palette (implemented, see [ADR 0022](decisions/0022-command-palette.md))
The detailed plan is [plans/archive/command-palette.md](plans/archive/command-palette.md).

`:` or `ctrl+p` searches the actions of the view and runs one.

Out of scope for M27: the hunk keys of the diff pane, recently used actions, user-defined commands, pasting into the search.

## M28: Mouse support (implemented, see [ADR 0023](decisions/0023-mouse-support.md))
The detailed plan is [plans/archive/mouse-support.md](plans/archive/mouse-support.md).

Click to select and focus, double-click for `enter`, wheel to scroll; `ctrl+o` or `BRANCHY_MOUSE=off` turns it off.

Out of scope for M28: the mouse in dialogs and the palette, dragging, hover, right-click menus, clicking hunks.

## M29: Layout and depth (implemented, see [ADR 0024](decisions/0024-layout-depth.md))
The detailed plan is [plans/archive/layout-depth.md](plans/archive/layout-depth.md).

Inner pane padding, dialogs over the dimmed view, tinted selection, a pill for the focused title, section rules, a grouped footer, and one pane when the list is empty.

Out of scope for M29: content-aware pane split, redesigned Log rows, dividers in the detail panes, section headings in Status.

## M30: Log redesign (implemented, see [ADR 0025](decisions/0025-log-redesign.md))
The detailed plan is [plans/archive/log-redesign.md](plans/archive/log-redesign.md).

Box-drawing graph with commit dots, pill ref chips, dimmed short author and age, and day separators.

Out of scope for M30: a layout of our own, collapsing merged branches, an author color per person.

## M31: Branches redesign (implemented, see [ADR 0026](decisions/0026-branches-redesign.md))
The detailed plan is [plans/archive/branches-redesign.md](plans/archive/branches-redesign.md).

Pills for `gone`, `merged`, `wt` and ahead/behind, ages colored by freshness, a list pane sized to its rows, and a detail pane with a header card, a diffstat vs base and a commit list with dots and day separators.

Out of scope for M31: graph lanes in the detail, a content-aware split for other views, a smooth age gradient.

## M32: Tags (implemented, see [ADR 0027](decisions/0027-tags.md))
The detailed plan is [plans/archive/tags.md](plans/archive/tags.md).

A 7th view (`7`) listing tags with a detail pane; create (`n`, or `t` from Log and Branches), delete (`d`, `D` also on a remote), push (`P`), jump to the commit in Log (`enter`), and the latest tag in the Branches detail.

Out of scope for M32: signing, moving a tag (`-f`), version sorting, `--follow-tags`, lightweight tags from the UI.

## M33: Status redesign (implemented, see [ADR 0028](decisions/0028-status-redesign.md))
The detailed plan is [plans/archive/status-redesign.md](plans/archive/status-redesign.md).

Section headings with counts instead of a tag column, `+N −N` on staged and unstaged rows, file-type icons (Nerd set only), and a summary card above the list.

Out of scope for M33: a folder tree mode, line counts for untracked files.

## M34: Commit editor redesign (implemented, see [ADR 0029](decisions/0029-commit-redesign.md))
The detailed plan is [plans/archive/commit-redesign.md](plans/archive/commit-redesign.md).

A summary card (branch, staged totals), a `Staged` section rule, and staged rows with status letter, icon, path and right-aligned `+N −N`.

Out of scope for M34: any change in behavior.

## M35: Line staging (implemented, see [ADR 0030](decisions/0030-line-staging.md))
The detailed plan is [plans/archive/line-staging.md](plans/archive/line-staging.md).

`v` in Status hunk mode selects one or more changed lines of the hunk, and `space`/`x` stage, unstage or discard only those.

Out of scope for M35: ranges across hunks, mouse selection, untracked files, editing a patch.

## M36: Secondary views redesign (implemented, see [ADR 0031](decisions/0031-secondary-redesign.md))
The detailed plan is [plans/archive/secondary-redesign.md](plans/archive/secondary-redesign.md).

Stash, Reflog, Worktrees and Tags get pills, ages colored by freshness, day separators (Stash and Reflog), header cards and dotted commit lists. Worktrees later dropped its pills for colored text.

Out of scope for M36: a worktree `dirty` pill, day separators in Tags.

## M37: Side-by-side diffs (implemented, see [ADR 0032](decisions/0032-side-by-side-diff.md))
The detailed plan is [plans/archive/side-by-side-diff.md](plans/archive/side-by-side-diff.md).

Diff panes draw old and new side by side when wide, and `|` switches between that and the unified diff.

Out of scope for M37: line mode in the split view.

## M38: Log commit actions (implemented, see [ADR 0033](decisions/0033-log-commit-actions.md))
The detailed plan is [plans/archive/log-commit-actions.md](plans/archive/log-commit-actions.md).

On the selected Log commit, `V` reverts it, `K` cherry-picks it onto HEAD, `R` resets the current branch to it (soft, mixed, keep or hard) and `o` checks it out detached.

Out of scope for M38: reverting or cherry-picking merge commits, several commits at once, editing the revert message.

## M39: Dialog redesign (implemented, see [ADR 0034](decisions/0034-dialog-redesign.md))
The detailed plan is [plans/archive/dialog-redesign.md](plans/archive/dialog-redesign.md).

Dialogs get the panes' look: the title on a border colored by risk, structured confirm bodies (cards, commit and file lists, pills), a button named after the action and a key footer inside the box. Keys are unchanged.

Out of scope for M39: scrolling inside a confirm, moving the panes to the dialog's row helpers.

## M40: File history and blame (implemented, see [ADR 0035](decisions/0035-file-history.md))
The detailed plan is [plans/archive/file-history.md](plans/archive/file-history.md).

`L` on a file (Status, Compare, a Log commit) lists the commits that touched it, renames followed, with each one's diff; `B` blames the file at the selected commit, and `,` digs to the version before a line's commit.

Out of scope for M40: history of other refs than HEAD, blaming uncommitted changes.

## M41: Full-history search in Log (implemented, see [ADR 0036](decisions/0036-log-search.md))
The detailed plan is [plans/archive/log-search.md](plans/archive/log-search.md).

`ctrl+f` in Log searches the whole history by message, author, added or removed text, regex in changed lines, or path; the matches replace the list, and the Log actions work on them.

Out of scope for M41: graph lanes for results, `--committer`, date ranges, saved searches, searching from other views.

## M42: Pull request status on Branches (implemented, see [ADR 0037](decisions/0037-pr-status.md))
The detailed plan is [plans/archive/pr-status.md](plans/archive/pr-status.md).

Each local branch shows its GitHub pull request (number, state, CI checks; review and URL in the detail pane), read through the `gh` CLI, and `o` opens it in the browser. `--no-forge` turns it off.

Out of scope for M42: creating pull requests, "PR merged" as a cleanup reason, polling on a timer, GitLab, telling fork PRs apart.

## Out of scope for the MVP
Submodules. (Interactive rebase moved to M17.) (Continuing a merge or rebase moved to M9.) (Stash moved to M7, hunk-level staging to M8.)

## Environment assumptions
- Minimum git 2.30 (`switch`, `--end-of-options`, `--porcelain=v2`). TODO(verify): only exercised on git 2.56 so far.
- Bare repos: exit with a clear error. Linked worktrees: work normally, since `-C <root>` handles them.
- Terminal under 60x15: show a "terminal too small" message instead of rendering panes.
