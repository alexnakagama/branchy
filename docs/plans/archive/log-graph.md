Status: done 2026-12-08

# Log graph (M21)
**Goal:** Log shows git's `--graph` lanes, colored per lane, with ref chips on commits. `a` switches between HEAD and `--all`, `y` copies the hash, and `n` creates a branch at the selected commit.   **ADR:** to write (0020)

## Decisions
- New `git.ListGraph` in `internal/git/graph.go`; `ListCommits`/`commitFormat` stay unchanged, since other code still uses them.
- Format: `--graph --color=never --decorate=full --format=%x1f%H%x1f%h%x1f%an%x1f%at%x1f%D%x1f%s%x1e`. Parsing is line-based: a line with `\x1f` is a commit and its graph prefix is the text before the first `\x1f`; a line without one is a graph-only connector row. `%s` never contains a newline.
- `--decorate=full` makes `%D` print `refs/heads/…`, `refs/remotes/…` and `tag: refs/tags/…`, so local, remote and tag refs can be told apart. Short names can't do that: `origin/x` could be a local branch.
- Graph characters stay git's ASCII (user choice). Each character is colored by lane (`column/2` mod palette). With `NO_COLOR` they're plain.
- Graph-only rows go in the list as skipped rows, using the same `listModel.skip` mechanism as the Branches headings (`internal/ui/branches.go:61`). The cursor never lands on them, and filtering hides them.
- The graph column is capped at `max(12, width/3)`, with a trailing `…` when cut. Only `--all` on busy repos gets this wide.
- Scope defaults to HEAD (user choice). `a` toggles `--all`, which stays in memory and survives `r`. The pane title shows `HEAD` or `all`.
- `y` uses Bubble Tea v2's `tea.SetClipboard` (OSC 52, v2.1.2 `clipboard.go:30`), so no new dependency.
- `n` reuses the Reflog prompt by pulling `branchAtRow` out into a generic `branchAt(label, hash, initial)`.
- Left out on purpose (user choice): single-commit cherry-pick `K` and compare `v`. Compare would need `checkIntegrationRef` relaxed (`internal/git/integrate.go:35-40`).

## Assumptions
- ⚠ `%D` honors `--decorate=full` in the git versions we support. The task 2 integration test checks this.
- Stash refs (`refs/stash`) and `HEAD` without `->` (detached) are shown as follows: stash is hidden, a detached HEAD gets a `HEAD` chip.
- The 500-commit limit (`-n 500`) counts commits, not graph rows.

## Touches
- `internal/git/graph.go` (new), `internal/git/graph_test.go` (new)
- `internal/ui/log.go`, `load.go`, `msgs.go`, `theme.go`, `keys.go`, `footer.go`, `reflog.go` (modify), `internal/ui/log_test.go` (new)
- `docs/keys.md`, `docs/architecture.md`, `docs/roadmap.md`, `docs/decisions/0020-log-graph.md`

## Risks
- `--graph` implies `--topo-order`, so `--all` on a large repo can be slow. It has to stay inside `readTimeout`, and a timeout shows as the normal error line.
- OSC 52 does nothing in some terminals, and in tmux it needs `set-clipboard on`. The info line says "copied" either way, and docs/keys.md has to mention this.
- When the list is filtered the graph rows are hidden, so lanes look broken. That's acceptable; document it.
