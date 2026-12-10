# Conventions

## Talking to git
- Always via `internal/git`'s runner. Pass `context.Context` so long ops can be cancelled.
- Machine-readable output only: `status --porcelain=v2 -z --branch`, and `for-each-ref`/`log` with `--format`. Every format field is terminated by NUL (`%00` for `for-each-ref`, `%x00` for `log`), which cannot occur in refs, subjects or author names; records are recovered by counting fields (`splitFields`), so untrusted text can't shift fields. The one other framing is `log --graph` (`parseGraph`), where git's graph characters precede each record: fields are still NUL-separated and a record is one line, which holds because no field of its format can contain a newline. Don't add one that can (`%B`, `%N`).
- Reads must not write: auto-refresh runs them unprompted, and a rewritten index can collide with the user's git on `index.lock` and look like a change. `cleanEnv` sets `GIT_OPTIONAL_LOCKS=0`; a work-tree `diff` also needs `-c diff.autoRefreshIndex=false`, which the variable doesn't cover (`TestFingerprintStableAcrossStatus`).
- Commit messages go through stdin (`git commit --cleanup=whitespace -F -`, so `#` lines survive), never interpolated into args.
- Branch names from user input are validated (`ValidateBranchName`: no leading `-`, no whitespace/control chars, `check-ref-format --branch`, output must equal input). Names of branches that already exist (switch, rename source, delete) skip the Unicode-whitespace check, since git allows it and passed as separate args after `--`. Revisions go after `--end-of-options`; commit hashes are matched against a hex regexp.
- Paths are passed after `--`, and the runner sets `GIT_LITERAL_PATHSPECS=1` so names like `*.txt` or `:(top)x` are literal. Diffs run with `--no-ext-diff --no-textconv`.
- Push refuses to re-create a branch whose configured upstream was deleted on the remote.
- Pull is `--ff-only`.
- Every push names its remote and a single refspec (`pushArgs`); never a bare `git push`, which lets config force, delete or send other branches.
- Push runs with `--porcelain`; the outcome comes from its per-ref lines (`parsePushPorcelain`), which are read only after the `To` line since a `pre-push` hook shares stdout.
- A force push is behind a confirm that lists what is overwritten, and sends exactly the previewed hash, leased on the full previewed remote hash (never a bare `--force-with-lease`). It is allowed only when `%(push)` equals the upstream.
- A remote delete is always leased on the full hash of what was shown (`--force-with-lease=<ref>:<hash>`), behind a destructive confirm, and only for the branch the remote's fetch refspecs map to that tracking ref.
- A remote name reaches `push` only if it is in `Remotes()`: git reads any other string as a path or URL.

## Talking to the forge
- Always via `internal/forge`, from a `tea.Cmd`, with a timeout. `gh` runs with prompts, colors and its update notice off.
- Machine-readable output only (`--json`), with a fixture-based parser test.
- Forge data is extra: a failure never sets the error line, and `ErrUnavailable` stops further calls.
- Never call it from auto-refresh: the API is rate-limited.
- Only `https://` URLs are handed to the browser.
- Tests never reach GitHub: they use a stub `gh`, a fake `prLister` and a replaced `openURL`.

## Hunks
- Patches come only from git's own `diff` output (ADR 0005). A whole hunk is sent to `git apply` unchanged. The only rewrite is `Patch.Lines`, which trims one hunk to the selected lines and recomputes its `@@` counts (ADR 0030). Never use `--recount`, `--3way` or fuzz.
- `FileDiff` pins `-U3 --src-prefix=a/ --dst-prefix=b/ --no-relative` so user config can't change the patch format. Don't add flags that change hunk shape.
- A hunk ends where its `@@` counts say, never at a line that merely looks like a header.
- Hunk actions apply only to plain modifications (`Patch.Plain`); refuse everything else with `Patch.Reason` before running git.
- The UI keeps the patch only while it is the diff on screen (`statusView.hunk.patch` is nil while loading and after a mutation). It is adopted together with the rows that draw it.
- Hunk indexes (`Hunk.Start`) are line indexes of the diff text; screen rows differ. Convert through `rowOf` (`detail.row`), never use one as the other.

## Stash
- Never pass `stash@{N}` from the UI. Carry the stash's commit hash and let `internal/git` resolve it to the current index right before the command; refuse if it is gone.
- Detect "nothing to stash" by comparing `refs/stash` before and after, not by matching git's output text.
- `StashPush` is the only command run with `GIT_LITERAL_PATHSPECS` off (`Runner.plainPathspecs`): it takes no user pathspec, and with literal pathspecs `stash -u` leaves untracked files in the work tree.
- Messages: one line, no control characters, at most 200 characters (`ValidateStashMessage`); passed as the value of `-m`.
- Don't use `git stash show` (its untracked support needs git 2.32); build the view from `git diff <hash>^1 <hash>` and `ls-tree` of `<hash>^3`.

## Merge and rebase
- Merge and rebase run against a preview (`git.Integration`, full hashes of HEAD and the target): `Merge`/`Rebase` re-resolve both right before running and refuse if either moved (`ErrPreviewStale`). Count with `rev-list` on those hashes, never on names, so the confirm and the counts describe the same commits.
- Staged or unstaged changes to tracked files refuse the operation (`ErrTrackedChanges`, and `integrateRefusal` in the UI); untracked files are left to git. Pass `--no-autostash` so user config can't stash behind the user's back.
- Only `refs/heads/` and `refs/remotes/` refs are integrated, passed after `--end-of-options`. The branch's short name is passed instead only when `rev-parse --symbolic-full-name` maps it to exactly that ref, so the merge message reads "Merge branch 'feature'" and an ambiguous name (a tag of the same name) can't pick another object.
- `Continue`/`Skip` re-check `InProgress` and refuse a mismatch. `Continue` accepts a merge, rebase or cherry-pick; `Skip(ctx, op)` a rebase or cherry-pick. Continuing revert and `am` is out of scope.

## Interactive rebase
- Extra environment goes through `runEnv`, for one call. `GIT_SEQUENCE_EDITOR` is a shell command: only paths go into it and into `exec` lines, quoted with `shellQuote`. Messages go in files, never on a command line.
- The todo and message files live in `--git-path branchy-rebase` (0700). They must outlive a stopped rebase; remove them only when no rebase is in progress.
- Any `exec` or `squash` that acts on "the commit just picked" must be guarded by HEAD having moved: `S` or an emptied commit leaves the previous one at HEAD.
- Force `commit.cleanup=strip` only together with a comment character no message line starts with (`commentChar`), or `#123 fix` lines are lost. `--continue` and `--skip` need the same config (`resumeState`).
- git forgets a killed `exec` line: an `exec` that matters must be repeatable and listed twice.

## Conflicts
- Name the sides of a conflict by what they are (`sideText`), never by "ours"/"theirs" alone: in a rebase they are the reverse of what the words suggest.
- Which sides exist comes from `ls-files -u -z`, not the status letters. Re-check it right before writing: `checkout --ours` on a resolved path overwrites the resolution.
- Before git or an editor writes a path, refuse one below a symlink or file, and one that is now a directory: git's forced checkout deletes what is in the way.
- The editor comes from `git var GIT_EDITOR` with the user's own `GIT_EDITOR` (`Runner.userEditor`; every other call forces `true`). The command is `sh -c '<editor> "$@"' <editor> <abs path>`, so the path is never parsed by the shell. Only `internal/git` builds it; the UI only passes it to `tea.ExecProcess`.

## Worktrees
- `worktree list --porcelain` is parsed without `-z` (git 2.36; the minimum is 2.30), the one exception to the `-z` rule. Distrust a record whose path line is not followed by `HEAD` or `bare`: skip and report it, and check every linked entry against `<common-dir>/worktrees/*/gitdir`. New parsers don't copy this.
- Worktree paths are passed after `--`. A path to remove must equal a `ListWorktrees` entry, never user input. Remove and prune take what the user confirmed and refuse with `ErrPreviewStale` if it changed.
- Never `worktree remove --force`. Check the target with `status --untracked-files=all` yourself (git's own check obeys `status.showUntrackedFiles`), and only after `rev-parse --git-common-dir` shows the directory still belongs to this repository, since `status` runs configured filters. `status` also misses `assume-unchanged` and `skip-worktree` edits: check `ls-files -v -z`.
- `worktree add` gets a local branch name only after `refs/heads/<name>` resolved; otherwise git guesses a remote branch or detaches at a tag.

## Compare
- A read-only view that shows several results from one comparison (a list, then a diff per item) resolves its refs to full hashes once and passes only those hashes to every later git call. `CompareDiff` re-checks them with `isFullHash` and passes them after `--end-of-options`, the path after `--` (pathspecs are literal).
- The list comes from two `-z` calls (`--name-status`, `--numstat`) joined by path; a count mismatch or a path missing from one of them is an error, never a guess. Diff output is pinned with `-M --src-prefix=a/ --dst-prefix=b/ --no-ext-diff --no-textconv --no-relative` so user config can't change it.
- "No common history" is `ErrNoCommonHistory`, not an empty or two-dot diff.

## File history and blame
- `FileLog` runs `log --follow -M --name-status -z` with a `%x1e`-led format, which tells a commit apart from a name-status record. A commit with no record (a merge) takes the path the file had at that point. Every later call uses the commit's own path, never the current name.
- A single commit is described with `show -m --first-parent --root` (`firstParentFlags`): `--diff-merges` needs git 2.31, and `diff-tree` ignores `--first-parent`. `FileDiffAt` gets both names of a rename, so git can see it.
- Blame is read with `blame --porcelain --no-textconv`. git sends a commit's headers only the first time, so `parseBlame` caches them by hash; `filename` can be repeated and C-quoted, and the `previous <hash> <path>` before it (what `,` blames; absent when there is no older version) goes with it; the content line starts with a tab; a NUL in it means a binary file (`ErrBinaryBlame`).
- `blame` rejects `--end-of-options`: a revision starting with `-` is refused instead.
- Blame rows are drawn (sanitized, highlighted, lines cut at 1000 bytes) in the load Cmd, never in `render`.

## Reflog
- Read with `reflog show --date=unix --format=<%H %h %gd %gs, NUL-separated>`. The time comes from the `HEAD@{<unix>}` selector; the displayed selector is rebuilt from the position and never passed back to git. Entries are addressed by their full commit hash.
- The action is the part of `%gs` before the first `: `; a subject without one has no action. Subjects come from commit messages and branch names: sanitize them.
- `CreateBranchAt` and `ResetKeep` take full hashes only, verify they still name a commit, and pass them after `--end-of-options`. Never match on git's error text for `reset --keep` refusals; show it as is.
- `ResetKeep` is the only reset in branchy and never uses `--hard`.

## Cherry-pick
- `CherryPick` takes full commit hashes only (40 or 64 hex digits, no duplicates, at most 1000), checks each still names a commit, and passes them after `--end-of-options`. It re-resolves HEAD and refuses with `ErrPreviewStale` if it is not the HEAD the scan used (`CherryScan.Head`), then runs the same `preflight` as merge and rebase.
- Candidates are listed by git's own filter (`--cherry-pick --right-only --no-merges`), oldest first, capped at 200 (the newest are kept; the title says "newest 200 of N"). Subjects are sanitized and clipped before they reach a checklist or confirm.
- Plain `git cherry-pick`: no `-x`, `--allow-empty` or `--keep-redundant-commits`. A pick that stops halfway leaves the earlier commits; `X` undoes all of them and the banner says so.

## Branch cleanup
- A bulk delete carries the full hash each branch had when it was analysed (`git.Candidate.Hash`); `DeleteBranches` re-resolves `refs/heads/<name>` right before each `branch -D` and keeps a branch that moved or is checked out now. The scan reads every hash in one `for-each-ref`, so a branch is analysed at exactly one hash. Failures don't stop the batch; they come back joined, one line each ("x kept: ...").
- Patch-ids (squash detection) come only from diffs run with `diffFlags` (`--no-ext-diff --no-textconv --no-renames --binary -U3`, fixed prefixes), so user config can't change them. A diff or log too large to read is "no match", never an error.
- The base is a full ref, never `HEAD`, checked by `checkBase` before it reaches git; no base means no tag and no cleanup (`ErrNoBase`). The expensive scan runs only on `c`; refresh does the single `--merged` call.

## Errors
- Git functions return `error` wrapping git's trimmed stderr (or its last stdout line when stderr is empty, as for merge conflicts). The UI shows it in the footer (`errLine`: the first three lines, splitting on `\r` too, since git progress output rewrites a line with it); it never panics or exits on a git error.
- `RunAllow` sets `Result.ExitCode` for an accepted non-zero exit. A caller that accepts a code used for more than one thing must tell them apart, as push does: exit 1 without a rejected ref is still an error.
- A refused push is a `*PushRejectedError`; its `Upstream` is set only when a rebase would fix it.

## Code layout
- Keep files small and about one thing: aim for under ~300 lines (tests may run longer). When a file grows past that, split it by concern within the same package, named after the concern (`worktree_remove.go`, `branch_actions.go`), with tests split to match (`worktree_remove_test.go`).
- Don't add sub-packages just to group files: a Go folder is a package boundary. `internal/ui/components` exists because it doesn't depend on the app.
- A new refresh load counts itself in `App.auto.inflight`, and its message is listed in `update` where the count goes down.
- List ids must not depend on position where the list can change from outside (see `stashView.set`): auto-refresh would move the selection under the user.
- State belongs to the view that uses it (`statusView.hunk`, `reflogView.deleted`, `stashView.offer`), not to `App`. `App` keeps only what is shared: context, size, active view, detail pane, repo status, modal, busy lock, messages.
- `App.update` only routes: each message type gets an `on…` handler next to the code it concerns.

## UI
- Key bindings live in `internal/ui/keys.go` as `key.Binding`s with help text, so `?` help stays accurate.
- Colors and styles live only in `internal/ui/theme.go`, glyphs only in `internal/ui/styles.go`. Views draw icons from the `icons` table, never a literal glyph; both sets (Nerd Font, the default, and Unicode) define every field, one cell wide (except `iconSet.files`, false in the unicode set, where `fileIcon` returns `""`). `cmd/branchy` reads `BRANCHY_ICONS=unicode` and calls `ui.SetIcons`; UI code doesn't read the environment. `BRANCHY_SYNTAX=off` goes the same way, through `ui.SetSyntax`, as does `BRANCHY_DIFF=auto|split|unified` through `ui.SetDiff`.
- A color is a role in `palette`, set in `darkPalette`, `lightPalette` and `basicLightPalette` (16 colors); a new style is declared in `theme.go`, built in `applyPalette` and listed in `everyStyle` (`theme_test.go`). `ui.SetTheme` (`BRANCHY_THEME`, `NO_COLOR`, the detected background) runs only before the program starts, since `drawDetail` reads the styles in a Cmd (ADR 0019).
- Badges and ahead/behind are pills from `pill()` (`log.go`), `[text]` in monochrome. Ages use `ageStyle` (under 24 h, up to 30 days, older); the text still states the age.
- A new pill reuses a chip pair by meaning: Local (a branch, a commit), Head (checked out), Merged (history brought in), WT (rebase), Behind, Gone (deleted, reset), Tag. The table is in ADR 0031. The Worktrees view uses colored text, not pills.
- Day separators in a newest-first list come from `dayBreaks`, as `listModel.skip` rows with a `dayMark` id. `kvBlock` sanitizes its values, so a card row holding a pill is drawn with `kvLine`.
- Never say something with color alone. Where nothing else shows it, add a cue when `monochrome` is set.
- Token colors are `palette.syntax`, one per `tokClass`; chroma only lexes (`syntax.go`). Repository content is untrusted input to the lexer: keep the size limits, the time budget, the recover and the token check, and call the lexer through `highlightWithin` (ADR 0018).
- A pane's title sits on its top border (`pane`); the body has no title row. The focused pane's title is bold, not a pill (`paneTop`); monochrome keeps the `▸` of `focusTitle`.
- Padding lives in `pane()` only (`Padding(0,1)`). Size bodies with `paneInner(w)` (`w-4`) and never pad inside a view (ADR 0024).
- The selected row is a background tint (`styleSelected`, `styleSelectedBlur` when the detail pane has focus); monochrome uses `Reverse`+bold, or bold when unfocused. Section headings are drawn with `sectionRule`; components get it as `Theme.Section`.
- `components` can't import `ui`: the view styles the text and the component only lays it out. `Editor.Header`, `Footer` and `FooterRight` take sanitized, already styled rows; cut them with `ansi.Truncate`, and cut the left part of a row, never the right cell.
- Dialogs, the palette and help are drawn with `overlay(dimmed(panes), box, w, h)` (`overlay.go`), never `lipgloss.Place` over a blank body. Under `NO_COLOR` the base is only stripped and the dialog gets a drop shadow.
- A confirm is a `confirmSpec` passed to `a.confirmDialog`: a title, a `yes` label that names the action (`Delete feat/x`), a kind and a `dialogBody`. The question is the body's first block (ADR 0034).
- Kinds: `KindDanger` (red, starts on Cancel) for anything that deletes, discards or rewrites; `KindWarn` (yellow) for a risk that destroys nothing by itself, with `focusCancel` if Cancel should be the default; `KindNormal` otherwise. The title gets `! ` (warn) or `✕ ` (danger), so the kind shows without color.
- Build bodies from `dText` (wrapped, never cut), `dCard`, `dPills` and the lists `dCommits`, `dFiles` and `dList`, which are cut to the height with `… N more`. A `dCard` is dropped on a short screen, so it must not be the only place something is said. Nothing scrolls in a confirm, so what must be read goes in a `dText`. Blocks sanitize their own input; a hand-written `fixed` block must do it itself.
- List rows are laid out with `columns()` and `joinCells()` (`columns.go`): measure the natural widths when data loads (`set`), never in `render`, which must cost no more than the rows on screen (format ages with `relSince` and the load time); give each column a `drop` priority for narrow panes, and sanitize text before it becomes a cell. Rows return one styled string; the selected row strips the styles.
- A list with heading rows sets `listModel.skip`: headings are never selected and a filter hides them. Count items with `count()`, not `len(ids)`.
- Status headings are list rows with `skip` (ids `headingMark`+title), as in Branches; entry ids stay `sec digit + name`, and `statusView.entries` is indexed per list row, heading rows included (`entry.heading`). Views draw file-type glyphs with `styledFileIcon` (`theme.go`), which colors by type what `fileIcon` returns; `fileIcon` is `""` when `icons.files` is false (unicode set): the icon column then has width 0. The Status summary card is `statusView.header()`, outside the list; anything that maps a row or a height must account for `len(header())`.
- A pane with nothing to list shows `emptyState(icon, title, hint, w, h)`. An empty list takes the whole width (`rightW == 0`), so the empty state appears once.
- Footer hints are `[]hint{key, label}` with full words (`footer.go`), in three groups from `hints()`: view keys, shared keys (`/ f p P`, dim keys) and `pinned` keys, split by a dim `│`. Put the keys that must stay on a narrow terminal in `pinned`; `fitHints` drops shared hints first, then view hints.
- Views don't cache git state they can re-read; a refresh replaces it. The one exception is the right pane's latest load, kept so a resize can redraw it without git (`detail.cache`).
- A detail loader only fetches. Drawing happens in `drawDetail`, in a Cmd: set `detailResult.diff` for unified diffs and `detailResult.head` for a structured header (`kvBlock`). A `head` runs with the pane width and sanitizes what it prints (`kvBlock` and `messageRows` do). Free text such as a commit message goes in the header, never through `renderDiff`, which would color a `- bullet` as a removed line.
- `renderDiff` takes sanitized text and returns exactly one row per line, except that a file's header lines share one bar row. It cuts rows to the width itself. Anything that decodes text after sanitizing (unquoting a path) must sanitize again.
- Every command that produces a diff for display pins `--src-prefix=a/ --dst-prefix=b/`.

## Tests
- Parsers: table-driven tests on fixture strings (empty repo, detached HEAD, no upstream, renames, paths with spaces/newlines).
- Actions: integration tests that `git init` in `t.TempDir()`, set `user.name`/`user.email` locally, and assert results via the parsers.
- UI: test model `Update` logic with synthetic messages where practical; no snapshot tests for now.

- UI flow tests (`internal/ui/flow_test.go`) drive `Update` with key messages against a real temp repo; `harness_test.go` feeds only the app's own messages back, because spinner ticks and cursor blinks reschedule forever.
