# 0026: Branches home redesign (M31)

Status: accepted (2026-12-09), implemented. Builds on [0024](0024-layout-depth.md) and [0025](0025-log-redesign.md).

## Decision
The Branches view reads at a glance.

1. **Pills.** `gone`, `merged`, `wt` and ahead/behind (`trackPills`) are drawn by one `pill(label, plain, body, edge)` helper (`log.go`), extracted from `refChip`. Without colors it prints `[label]`, like the Log pills. Merged branch names are dimmed. `measure()` uses `ansi.StringWidth` of the rendered cells, since pill edges add width.
2. **Age by freshness.** `ageStyle(t, now)`: under 24 h normal fg (`styleAgeNew`), up to 30 days muted (`styleAgeMid`), older faint (`styleAgeOld`); a zero time is Mid. The text always states the age, so color is never the only cue.
3. **List sized to its rows.** On Branches only, `geometry()` gives the list `min(max(prefWidth, 28), width/2, width-20)`. `branchesView.prefWidth()` is the non-flex column widths, 24 for the subject, the gaps and the pane padding. Other views keep the 2/5 split. Mouse hit-testing reads `geometry()`, so it follows.
4. **Header card.** `branchHead(b, base, merged, stat)`: the name is a pill (head style when current), the upstream row adds `trackBar` (`████░░ 4 ahead · 2 behind`, text only in monochrome), and a `changed` row shows `+A −D across N files`.
5. **Diffstat vs base.** The detail loader runs `git.Compare(base, ref)` only when there is a base, the branch isn't merged and isn't the base. A failure leaves the row out and the detail still loads; `context.Canceled` is returned. The cache key is unchanged.
6. **Commits.** `branchCommits` draws `●` dots with day separators (`dayLabel`) from the `ListCommits` data, authors through `shortName`, ages through `ageStyle`. `commitList` stays for worktrees.
7. **Styled detail via `head`.** The whole branch detail is `detailResult.head` with `text` empty, because `prepareDetail` sanitizes `text` and would strip the styles. `detailResult` is unchanged.

## Rejected
A `ListGraph(rev)` with lanes in the detail: a new git function and parser for little gain on a mostly linear branch log.

## Cost and limits
- `Compare` runs once per branch@hash (cached by the detail key). If it proves slow on big repos, keep only `--shortstat`.
- Pills are 4 cells wider than the old tags, so at very narrow widths the track column drops sooner.
- The list width follows the loaded rows, so it can change after a refresh.

## Deviations from the plan
None.
