# 0020: Log graph (M21)

Status: accepted (2026-12-08), implemented

## Decision
Log shows git's own commit graph and the refs on each commit.

1. **Git draws the graph.** `ListGraph` runs `log --graph`; branchy colors the characters by lane (two columns each) and never lays out history itself. The characters stay git's ASCII.
2. **Format:** fields are NUL-separated, like every other listing, so an author or subject can't shift them. A record is one line: a line with a NUL is a commit and what precedes the first NUL is its graph; any other line only joins lanes. Hashes must be hex.
3. **Refs** come from `%D` with `--decorate=full`, which keeps a local branch called `origin/x` apart from a remote one. Branches, tags and HEAD become chips; anything else is dropped. At most 6 chips are drawn, then `+N`.
4. **Config can't change the output:** `--color=never`, `--no-show-signature` (no gpg run or extra lines), `--decorate=full`, `--decorate-refs` (so `log.excludeDecoration` can't hide chips), `--encoding=UTF-8`. A commit git gives no date (broken author line) is listed without an age.
5. **Scope:** HEAD by default, `a` for HEAD plus `--branches --remotes --tags`. Not `--all`, which also walks stashes, notes, `refs/prefetch/*` and `refs/original/*`. The title shows the scope of the rows on screen; a failed load goes back to it.
6. **Rows that only join lanes** are `listModel.skip` rows, like the Branches headings: never selected, hidden by a filter.
7. **Actions:** `y` copies the full hash with `tea.SetClipboard` (OSC 52, no new dependency). `n` uses the Reflog's branch prompt (`branchAt`) and `CreateBranchAt`; nothing existing changes, so there is no confirm.

`ListCommits` is unchanged; other views still use it.

## Rejected
`%x1f`/`%x1e` separators: commit text can contain them. Drawing our own lanes: a second layout of what git already draws. Box-drawing glyphs were rejected here too, and later adopted as a glyph swap over git's layout: see [ADR 0025](0025-log-redesign.md).

## Cost and limits
- `--graph` implies `--topo-order`, so without a commit-graph file git may walk the whole history, in either scope and on every refresh. It runs under the read timeout, fails with the usual error line, and a newer load stops the older one. `git commit-graph write` makes it fast.
- The 500 limit counts commits, not rows.
- A graph wider than a third of the pane (at least 12 cells) is cut, and further on a narrow pane, down to 6 cells.
- OSC 52 does nothing in some terminals, and branchy can't tell.
- Cherry-picking or comparing a single commit from Log is not offered. Comparing would need `checkIntegrationRef` relaxed.

## Deviations from the plan
NUL separators instead of `%x1f`/`%x1e`; `--no-show-signature`, `--decorate-refs` and `--encoding=UTF-8` added; `--branches --remotes --tags` instead of `--all`; the log load has its own sequence number and cancels the one it replaces; the graph is cut further on narrow panes; chips are ordered by kind and the filter matches them.
