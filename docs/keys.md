# Key map

Bindings are defined in `internal/ui/keys.go`. Update this file when they change.

> **Seeing empty boxes or `?` instead of icons?** branchy draws [Nerd Font](https://www.nerdfonts.com) icons by default. Without such a font, start it with `BRANCHY_ICONS=unicode branchy`.

Diffs are syntax highlighted; start with `BRANCHY_SYNTAX=off branchy` to turn that off.

Diffs are drawn side by side (old left, new right) when the diff pane is at least 120 columns wide, and unified otherwise. `|` switches between the two for the session; start with `BRANCHY_DIFF=split` or `BRANCHY_DIFF=unified` to fix the starting choice (`auto` is the default). A pane under 70 columns is always unified.

Changes made outside branchy (an editor, git in another terminal) appear on their own: when the terminal regains focus, and within a few seconds otherwise. Start with `BRANCHY_AUTOREFRESH=off branchy` to refresh only with `r`.

Colors follow the terminal's background. If branchy guesses wrong (this can happen under tmux), or starts slowly because the terminal does not answer, set `BRANCHY_THEME=light` or `BRANCHY_THEME=dark`. `NO_COLOR=1` (any non-empty value) turns colors off; the focused pane is then marked with `▸`.

## Mouse
| Mouse | Action |
|---|---|
| Click a header tab | Switch to that view (a filter being typed is accepted first) |
| Click a list row | Select it |
| Double-click a list row | Same as `enter` |
| Click the right pane | Focus it, like `tab` (a filter being typed is accepted first) |
| Wheel over the list | Move the selection one row |
| Wheel over the right pane or the help | Scroll three lines |

Dialogs and the command palette ignore the mouse, so a confirm is only answered from the keyboard. While an interactive rebase or fixup runs, the list and the tabs ignore it too.

`ctrl+o` turns the mouse off and on (also over the help and while typing a filter, not over a dialog or the palette); start with `BRANCHY_MOUSE=off branchy` to keep it off. While it is on, hold `Shift` to select text with the terminal (some terminals use another key, e.g. `Option` in iTerm2). Under tmux, events arrive only with `set -g mouse on`.

## Command palette
`:` or `ctrl+p` lists the actions of the current view and the global ones, each with its key. Type to search (fuzzy), `up`/`down` (or `ctrl+p`/`ctrl+n`) move, `enter` runs, `esc` closes. Running an action is the same as pressing its key, so confirms and refusals work as usual. A dimmed action says why it can't run, and `enter` does nothing on it.

`ctrl+p` also works while typing a filter and from help; `:` is filter text there. Neither opens it over a dialog. The hunk keys of the Status diff pane and the movement keys are not listed.

## Global
| Key | Action |
|---|---|
| `1` `2` `3` `4` `5` `6` `7` | Branches / Status / Log / Stash / Reflog / Worktrees / Tags view |
| `tab` | Move focus between list and detail pane |
| `?` | Help. `j`/`k`, `ctrl+d`/`ctrl+u` and `g`/`G` scroll it; any other key closes it |
| `r` | Refresh |
| `:` `ctrl+p` | Command palette (see below) |
| `ctrl+o` | Mouse on / off (see Mouse) |
| `\|` | Diffs side by side / unified. Refused with "too narrow for split diff" in a pane under 70 columns. Typed as text in a filter. |
| `f` `p` `P` | Fetch / pull (fast-forward only) / push. A branch with no upstream is pushed to the only remote; with several, `P` asks which (type its name), pushes and sets the upstream. `P` needs no confirm and says what it sent. If the remote is ahead it fetches and offers the `b` rebase onto the upstream (confirm); nothing is pushed until you press `P` again. |
| `F` | Force push. The confirm (default Cancel) lists the commits overwritten on the remote and the ones sent, as of the last fetch; the push is leased on that remote commit. Refused with no upstream, or when a plain push of the branch would not go to its upstream. |
| `C` | Continue the merge, rebase, cherry-pick or revert in progress, once its conflicts are resolved and staged (no confirm; git's prepared message is used) |
| `S` | Skip the commit a rebase, cherry-pick or revert stopped on (confirm, default Cancel: its changes and any resolution are dropped) |
| `X` | Abort an in-progress merge, rebase, cherry-pick or revert (confirm); for a cherry-pick it undoes every commit picked in that run |
| `q`, `ctrl+c` | Quit |

## Navigation (all lists)
`j`/`k` or arrows move, `g`/`G` jump to top/bottom, `ctrl+d`/`ctrl+u` page, `/` filter, `esc` clears the filter or closes a modal. The "Local" and "Remote" headings of the Branches list are skipped, and hidden while filtering.

## Branches
| Key | Action |
|---|---|
| `enter` | Checkout selected branch. A remote branch with no local twin creates a tracking branch. |
| `n` | New branch from HEAD and switch to it (prompt) |
| `t` | Tag the selected branch's tip (name prompt, then a message editor; see Tags). The detail header shows the latest tag the branch contains. |
| `R` | Rename (prompt) |
| `d` | Delete (confirm; `D` force, also confirm). On a remote branch `d` deletes it **on the remote** (confirm, default Cancel, names the remote and hash), leased on that hash: refused if it moved since the last fetch. `D` is refused there. |
| `u` | Set the upstream of a local branch (prompt, prefilled with the current one or `<first remote>/<branch>`). Empty input unsets it. |
| `m` | Merge selected into HEAD. The confirm previews it: commits incoming, and whether it can fast-forward or makes a merge commit. |
| `b` | Rebase HEAD onto selected. The confirm previews the commits replayed, any merges or already-applied commits that are dropped, and how many are already pushed (then it says a force push is needed); it is destructive (default Cancel) when commits are rewritten. |
| `i` | Interactive rebase of the **current** branch: open the [Interactive rebase](#interactive-rebase) view. |
| `K` | Cherry-pick: list the selected branch's commits that HEAD lacks (oldest first, merges and already-applied changes left out), tick some (`space`, `a` for all), then confirm. Nothing is pre-ticked. Conflicts use `C`/`S`/`X`. |
| `w` | New worktree with the branch checked out (prompt, default `../<repo>-<branch>`; a relative path is from the repository root). A remote branch uses its local twin, or creates a tracking branch. Refused for a branch that is already checked out, and for a path that exists. |
| `v` | Compare: open the read-only [Compare](#compare) view for the selected branch. |
| `o` | Open the selected branch's pull request in the browser. With none it says "no PR for <branch>". |
| `c` | Clean up: scan for merged, squash/rebase-merged and gone branches, pick them in a checklist, then confirm (default Cancel). Merged and squash-merged ones are pre-ticked; gone branches that are not merged are unticked and red. |

A branch checked out in another worktree carries a dim `wt` tag and the detail pane shows the path. `enter` and `d`/`D` refuse it with "checked out in <path>", and cleanup never lists it. Merge, rebase, cherry-pick, compare and rename work as usual.

Branches already merged into the default branch carry a `merged` pill (their names are dimmed). The default branch is the remote's HEAD (`origin`, or the only remote), else local `main`, else `master`; the detail pane names it. With none of them there is no tag and `c` says so. The checked-out branch, the base, the base's local twin (`main` for `origin/main`) and `main`/`master`/`develop`/`trunk` are never listed. A branch still at the base's commit is listed as "no work of its own" and left unticked. Squash and rebase merges are only found by the scan (`c`), not by the tag.

A local branch with a GitHub pull request carries a `#N` pill, colored by state (open, draft, merged, closed), with `✓`, `✗` or `●` for passing, failing or pending checks; the detail pane adds its title, review, checks and URL. They are read through the `gh` CLI at startup, on `r` and after fetch, pull and push. Without `gh`, a login or a GitHub remote, or with `--no-forge`, there are no pills.

Checklist keys: `j`/`k` move, `space` toggles, `a` ticks every row that is not red (or clears them; red rows are ticked one by one), `enter` accepts (needs at least one tick), `esc` cancels. If a branch moved after the scan, or is checked out now, it is kept and named in the error.

Before `m`/`b`/`K` ask anything they refuse: an operation already in progress, a detached HEAD, a branch with no commits, and staged or unstaged changes to tracked files (untracked files are fine). "Already up to date" is reported without a confirm. If HEAD or the branch moves while the confirm is open, the operation is refused with "changed since the preview; refresh".

While a merge, rebase, cherry-pick or revert is in progress the banner says what is left: "N conflicted, O/T/e/space in Status" (see [Status](#status)) or "no conflicts left, C to continue". The footer shows `C`/`S`/`X`.

## Status
| Key | Action |
|---|---|
| `space` | Stage / unstage selected file |
| `a` | Stage all. With conflicts left it confirms first (default Cancel): they are all marked resolved as they are. |
| `x` | Discard changes to selected file (confirm) |
| `c` | Commit (message modal): counts the subject (warns past 72), hints when line 2 is not blank and lists the staged files. `enter` commits, `shift+enter` starts a new line; `esc` closes and keeps the text for the next `c`, as does a failed commit. |
| `A` | Amend last commit (message modal prefilled). The title warns when that commit is already pushed. |
| `M` | Fix the staged changes into an earlier commit: open the commit picker ([fixup mode](#fixup-mode)). Refused with nothing staged, with unstaged changes to tracked files (untracked files are fine), with conflicts or an operation in progress, or with a detached HEAD. |
| `s` | Stash all changes incl. untracked, optional message (prompt) |
| `L` | Open the [File history](#file-history) of the selected file (any section) |
| `tab` | Focus the diff pane: hunk mode |
| `O` / `T` | Conflicted file only: take ours / theirs whole and stage it (confirm, default Cancel; the confirm says what that side is, which swaps in a rebase). A side that has no version of the file deletes it, and the confirm says DELETE. |
| `e` | Conflicted file only: open it in your git editor (`GIT_EDITOR`, `core.editor`, `VISUAL`, `EDITOR`). It does not mark the file resolved; `space` does (confirm). |

`O`/`T`/`e` work after a merge, rebase, cherry-pick, revert or stash pop. Symlink and submodule conflicts are refused. `O`/`T` are also refused if the file is no longer conflicted or the operation in progress changed since the confirm opened.

### Status: committed, not pushed
Below the working-tree files, rows tagged `unpushed` list what your local commits change that isn't pushed: one row per file, with net `+`/`−` counts, from the merge-base with the upstream (so commits only on the remote don't show). Without a usable upstream (none, gone, or detached HEAD) the default branch is the base, and the diff title says "(no upstream) vs main". The diff pane shows the file across all those commits.

The section is read-only: `space`, `x`, `O`, `T`, `e` and the hunk keys answer "already committed; P pushes it" (or "this section is read-only" where `P` would refuse: a detached HEAD or a gone upstream). `a`, `c`, `A`, `M`, `s`, `L` and `P` work as on any row. A file that is committed and modified again has a row in both places.

### Status: hunk mode (diff pane focused)
Works on plain modifications of tracked files. Untracked, conflicted, binary, new, deleted, renamed and mode-only changes are refused with a message pointing at the whole-file keys.

| Key | Action |
|---|---|
| `n` / `N` | Next / previous hunk (marked with `▌`; the pane title shows "hunk 2/5") |
| `space` | Stage the hunk, or unstage it in the staged section |
| `x` | Discard the hunk (confirm, default Cancel; unstaged section only) |
| `v` | Select lines of the hunk: [line mode](#status-line-mode). Needs the unified diff (`\|`) |
| `j` `k` `g` `G` `ctrl+d` `ctrl+u` | Scroll |
| `tab` | Back to the file list |

Hunk mode ends by itself when the selection moves to another file or section (for example after staging the last hunk), so a repeated key press can't act on it unseen. Hunks past the display cap (5000 lines) can't be selected; use the whole-file keys.

### Status: line mode
`v` in hunk mode, on the first changed line of the hunk. The selected lines are marked with `┃`, and the pane title shows "hunk 2/5 · lines 3–4" (counted from the first line under the `@@`).

| Key | Action |
|---|---|
| `j` / `k` (or `down` / `up`) | Move to the next / previous changed line; context lines are skipped |
| `J` / `K` | Extend the selection down / up |
| `space` | Stage the selected lines, or unstage them in the staged section |
| `x` | Discard the selected lines (confirm, default Cancel; unstaged section only) |
| `v` / `esc` | Back to hunk mode |
| `n` / `N` | Back to hunk mode, on the next / previous hunk |
| `g` `G` `ctrl+d` `ctrl+u` | Scroll |
| `tab` | Back to the file list |

A selection stays inside one hunk. After an action that works you are back in hunk mode. Line mode also ends when the diff turns side by side (`|`, or a wider terminal).

## Log
The newest 500 commits with git's `--graph` lanes drawn in box-drawing glyphs (`●` commit, `○` merge, `◉` HEAD), one color per lane, and a pill for each branch, remote branch and tag on a commit (the icon tells the kinds apart; `[name]` without colors). The author is shown by first name, dimmed, and `── Today ──` style day separators split the list. The title says whether it lists `HEAD` or `all`.

| Key | Action |
|---|---|
| `enter` | Toggle patch / stat in the detail pane |
| `a` | Show the history of HEAD (default) / of HEAD and all branches, remote branches and tags. Kept across `r`, not across restarts |
| `ctrl+f` | [Search](#history-search) the whole history |
| `esc` | Clear the `/` filter; with none, cancel or clear the search |
| `t` | Tag the selected commit (name prompt, then a message editor; see Tags) |
| `y` | Copy the full commit hash |
| `n` | New branch at the commit (prompt for the name; no switch) |
| `V` | Revert the commit: add a new commit on HEAD that undoes it, with git's default message (confirm) |
| `K` | Cherry-pick the commit onto HEAD (confirm) |
| `R` | Reset the current branch to the commit: pick a mode (`j`/`k`, `enter`; table below), then confirm (default Cancel for every mode) |
| `o` | Check the commit out with a detached HEAD (confirm). git refuses if local changes would be overwritten |
| `L` | [File history](#file-history) of one of the commit's files: asks which, unless it changed only one. The history opens on this commit if it is listed. |

| Reset mode | Index | Files |
|---|---|---|
| `soft` | kept | kept |
| `mixed` | reset (nothing stays staged) | kept |
| `keep` | reset | updated; uncommitted changes are kept, and git refuses if they overlap |
| `hard` | reset | updated; uncommitted changes are **discarded** |

`V` and `K` refuse a merge commit, an operation in progress, a detached HEAD, a branch with no commits, and staged or unstaged changes to tracked files. Conflicts use `C`/`S`/`X`. `R` refuses an operation in progress, a detached HEAD and a branch with no commits; `o` refuses only an operation in progress. `V`, `K` and `R` need HEAD among the loaded commits (else "press a"; search results need not include it), and are refused if HEAD moves while the dialog is open.

`y` sends the hash to the terminal with OSC 52. Some terminals ignore it, and tmux needs `set -g set-clipboard on`; branchy gets no answer, so it says "copied" either way.

Rows that only join lanes, and day separators, can't be selected. A filter hides them, so the lanes of the matching commits look broken. A wide graph is cut with `…`. `/` also matches the names on the chips.

### History search
`/` filters only the loaded commits; `ctrl+f` asks git to search the whole history of the current scope (`HEAD` or `all`). The prompt takes terms separated by spaces, and a commit must match all of them, ignoring case:

| Term | Matches |
|---|---|
| `word` | The commit message (git pattern). Several words are one phrase: `fix crash` needs them together, in that order |
| `@name` | The author's name or email (git pattern) |
| `+text` | Commits that add or remove the literal text (`git log -S`) |
| `~regex` | Commits with an added or removed line matching the pattern (`git log -G`) |
| `path:p` | Commits that touch the file or directory `p` (taken literally) |

Quotes keep spaces within a term (`@"Ada Lovelace"`), and a term that starts with a quote is a plain word (`"@name"`). Each prefix can be used once. A `"` can't be searched for.

The results replace the list, without graph lanes, and the title shows the query and the number of matches (`500+` when there are more). The detail pane, `/` and the Log keys work on them. `a` and `r` run the search again, as does an automatic refresh. `ctrl+f` starts with the current query; submitting it empty clears the search. A search stops after 2 minutes (`+` and `~` are slow in a big repository); if it fails, the list stays as it was. Jumping to a tag that is not among the results clears the search.

## Stash
| Key | Action |
|---|---|
| `s` | Stash all changes incl. untracked, optional message (also in Status) |
| `enter` | Apply selected stash (keeps it) |
| `o` | Pop selected stash (applies, then drops only if it applied cleanly) |
| `d` | Drop selected stash (confirm, default Cancel) |

When a checkout from the Branches view fails and the loaded status is dirty, a confirm offers "Stash changes and switch?". The stash is kept and never popped automatically.

## Reflog
HEAD's reflog (newest 500), with the branches deleted in this session (`d`, `D` or the `c` cleanup) above it. The deleted list is kept in memory only and is lost on quit.

| Key | Action |
|---|---|
| `enter` | Toggle patch vs stat in the detail pane |
| `n` | New branch at the selected entry, without switching (prompt; a deleted branch's name is prefilled). git refuses a name that already exists, or a commit that `gc` has pruned. |
| `R` | Reset the current branch to the selected reflog entry with `reset --keep` (confirm, default Cancel). Uncommitted changes are kept; git refuses if they overlap. Refused on a detached or unborn HEAD, during a merge, rebase, cherry-pick or revert, on a deleted row (use `n`), and when the entry is already HEAD. If HEAD moves while the confirm is open: "changed since the preview; refresh". |

## Worktrees
The main worktree first, then the linked ones, each with its directory name, branch (or `detached <hash>`) and the tags `main`, `current` (where branchy runs), `locked` and `prunable` (directory gone; shown dim). The detail pane has the full path and recent commits.

| Key | Action |
|---|---|
| `d` | Remove the selected worktree (confirm, default Cancel). The branch is kept; ignored files in the directory are deleted. Refused for the main, current, locked or prunable one, one with modified or untracked files, one with a merge, rebase, bisect or similar in progress, one that contains another worktree, one with `assume-unchanged` or checked-out `skip-worktree` files, and one whose HEAD changed since the list was read (`r`). |
| `c` | Prune the entries whose directory is gone (confirm, default Cancel) |

## Tags
Tags, newest first, each with its name, `annotated` in colored text on annotated tags, the short target, the age and the subject. The detail pane has the target, tagger, date, the full message and the commits at the target.

| Key | Action |
|---|---|
| `enter` | Jump to the tagged commit in Log (switches Log to all-history if the commit isn't in the loaded scope). Refused for a tag that doesn't point at a commit. |
| `n` | New annotated tag at HEAD (name prompt, validated, then a message editor; an empty message is refused). An existing name is an error, never overwritten. |
| `d` | Delete the local tag (confirm, default Cancel) |
| `D` | Delete the tag locally and on a remote (asks which with several remotes; confirm, default Cancel) |
| `P` | Push the selected tag (`refs/tags/<name>`); asks which remote with several. "Push all tags" is in the palette. |

Signing, moving a tag (`-f`) and version sorting are not supported. `t` also tags from Branches and Log.

## Compare
Opened with `v` on a branch; it has no number key and the Branches tab stays lit. The left pane lists the files the branch changes against its base, from the merge-base like a pull request (`M  path  +12 −3`, `R  old → new`, `bin` for binary files), under a header with the base, the merge-base, ahead/behind and the totals. The right pane shows the selected file's diff. The base is the default base (see Branches); with none, or on the base itself, it is `HEAD` and the header says so. Read-only: nothing here changes the repository.

| Key | Action |
|---|---|
| `j` `k` | Pick a file; its diff loads on the right (`tab` scrolls it) |
| `t` | Switch the base between the default base and `HEAD` |
| `L` | [File history](#file-history) of the selected file, as of `HEAD` |
| `r` | Recompute from the refs |
| `esc` | Back to Branches with the selection kept (first clears an active filter) |

The files and diffs are pinned to the hashes taken when the comparison was computed; commits that land on the base later are not shown as changes ("behind main by N commits"). A comparison with no shared history is an error. At most 5000 files are listed.

## File history
Opened with `L` on a file in Status or Compare, or on a commit in Log; it has no number key and the tab you came from stays lit. The left pane lists the commits of `HEAD` that touched the file (newest 500), renames followed and marked `renamed from <old>`. The right pane shows what the selected commit did to the file (a merge against its first parent). A commit that only another branch has is not listed, and a path no commit touched says so. Read-only.

| Key | Action |
|---|---|
| `j` `k` | Pick a commit; its diff of the file loads on the right (`tab` scrolls it) |
| `B` | [Blame](#blame) the file as of the selected commit. Refused on a commit that deleted it. |
| `r` | Reload the history |
| `esc` | Back to the view you came from, with the selection kept (first clears an active filter) |

## Blame
`B` in File history. The file takes the whole width: line numbers, then the commit that last changed each line (hash, author and age, shown on the first line of each run of the same commit), then the code. The title says which version it is (`blame <path> @ <hash>`). A binary file is refused with "binary file; no blame".

| Key | Action |
|---|---|
| `j` `k` `g` `G` `ctrl+d` `ctrl+u` `/` | Move, and filter by hash, author or text |
| `enter` | Back to the history with the line's commit selected. Refused if it isn't among the commits listed. |
| `,` | Blame the version before the line's commit, to see past a change such as a reformat. A rename is followed. "no older version" if there is none. |
| `B` / `esc` | Back to the history (`esc` first clears an active filter) |

## Interactive rebase
Opened with `i` on the current branch; it has no number key and the Branches tab stays lit. It lists the commits since the merge-base with the default base, oldest first; the right pane shows the selected commit. Nothing changes until `enter` is confirmed.

| Key | Action |
|---|---|
| `p` `s` `f` `d` | Pick / squash into the commit above / fixup (squash, dropping its message) / drop. `p` also undoes a reword. |
| `r` | Reword (message modal, `enter` keeps it); the row is marked `*` |
| `J` `K` | Move the commit down / up |
| `enter` | Run the plan. The confirm (default Cancel) says how many commits are rewritten and already pushed, and which reflog entry undoes it. |
| `esc` | Back to Branches, discarding the plan (from the diff pane: back to the list) |
| `j` `k` `g` `G` `ctrl+d` `ctrl+u` `tab` | Move, and focus the diff |

Here `f`, `p`, `r` and `/` don't fetch, pull, refresh or filter, and `P`/`F` are refused. Switching views also discards the plan. While the plan runs the view stays; if nothing could be started (the branch moved, tracked changes) the plan is kept.

`i` is refused on another branch, with the same tracked-changes, detached and in-progress rules as `b`, with no default base, with no commits since it, with a merge commit among them, or with more than 200. `enter` (here and in fixup mode) is refused if an untracked or ignored file is where one of those commits has a file. `enter` refuses a plan that squashes the first commit, drops everything or changes nothing. Message lines starting with `#` are kept.

On a conflict, or a reword a commit hook rejects, the rebase stops: `C` continues (retrying the reword), `S` skips the commit (refused when a step such as the reword is what failed), `X` aborts. If the skipped commit was one that others were being squashed into, the rebase stops for good and only `X` goes on.

### Fixup mode
`M` in Status opens the same list as a picker (the Status tab stays lit). The range limits are those of `i`; a branch with 200 commits is also refused, when run.

| Key | Action |
|---|---|
| `enter` | Fold the staged changes into the selected commit. The confirm (default Cancel) names it and the staged files, and says how many commits are rewritten and already pushed, and how to undo it. |
| `esc` | Back to Status (from the diff pane: back to the list) |
| `j` `k` `g` `G` `ctrl+d` `ctrl+u` `tab` | Move, and focus the diff |

The plan keys and the other global actions do nothing here. A `fixup!` commit is made (commit hooks run) and rebased into place; the view then returns to Status. On a conflict `C` continues, and `X` aborts the rebase but leaves the `fixup!` commit at the tip (so does a rebase that can't start). `S` on that commit drops the changes. Changes that undo the whole target stop it too: `C` keeps the commit empty. If the staged content changed since `M`, nothing is done.

## Confirm modal
`y` confirms, `n`/`esc` cancels; `tab`/arrows move focus and `enter` activates the focused button. The text names the exact target ("Delete branch feature/x?"). Default focus is Cancel for destructive actions, so a stray `enter` does nothing.

Commit modal: `enter` commits, `shift+enter` (or `alt+enter`, `ctrl+j`, for terminals that send `shift+enter` as `enter`) starts a new line, `esc` cancels.
