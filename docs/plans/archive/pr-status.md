Status: done 2026-12-10
# PR status on the Branches view (M42)
**Goal:** Show each local branch's GitHub PR (number, state, CI checks, review) as a pill in Branches rows and in the detail pane; `o` opens the PR in the browser.   **ADR:** to write: `docs/decisions/0037-pr-status.md`

## Decisions
- New package `internal/forge` runs `gh`; `internal/git` stays git-only. The CLAUDE.md hard rule is extended to say "forge access goes through `internal/forge`".
- One call per load: `gh pr list --state all --limit 200 --json number,title,url,state,isDraft,headRefName,reviewDecision,statusCheckRollup`, matched to branches by `headRefName`. When several PRs share a branch, prefer open over merged over closed, then the highest number.
- Fetch at startup, after fetch/pull/push (`onOpDone`), and on `r`. Never on auto-refresh ticks (`autorefresh.go:19`, every 2s): the API is slow and rate-limited.
- Separate async load and message (`prsMsg`), like the extras in `loadStatus` (`load.go:90-108`). A failure hides the pills and never sets `a.err`.
- "Unavailable" is a state, not an error: `gh` not on PATH, not authenticated, or no GitHub remote → `forge.ErrUnavailable` → no pills, no hints, `o` is a no-op that shows info text.
- Opt-out: `--no-forge` flag in `cmd/branchy/main.go` (the user chose a flag; the other toggles are `BRANCHY_*` env vars).
- Open URL: `xdg-open` (Linux), `open` (darwin), `rundll32 url.dll,FileProtocolHandler` (windows), in `internal/forge`, started detached and never waited on in Update.
- Out of scope: creating PRs, "PR merged" as a cleanup reason, a timer poll, GitLab/glab, PRs from forks with the same branch name.

## Assumptions
- ⚠ `statusCheckRollup` mixes CheckRun (`status`/`conclusion`) and StatusContext (`state`) items; we fold them to pass/fail/pending/none.
- ⚠ `gh` resolves the repo from the cwd remote; we run it with `Dir = repo root` and `GH_PROMPT_DISABLED=1`, `NO_COLOR=1`, `GH_NO_UPDATE_NOTIFIER=1`.
- A 10s timeout per call; a timeout counts as unavailable for that load, not sticky.
- `--limit 200` covers active repos; older PRs simply show no pill.

## Touches
- `internal/forge/forge.go`, `internal/forge/prs.go`, `internal/forge/open.go` (+ tests, testdata) (new)
- `internal/git/proc_unix.go`, `proc_other.go` (export `Isolate`)
- `internal/ui/msgs.go`, `load.go`, `ops.go`, `app.go`, `branch_rows.go`, `branches.go`, `theme.go`, `keys.go`, `footer.go`, `help.go`, `palette_actions.go`
- `cmd/branchy/main.go`
- `CLAUDE.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/keys.md`, `docs/roadmap.md`, ADR 0037

## Risks
- `gh` may be slow (1–3s). The pills arrive after the branch list; they must not block or reorder rows.
- Tests can't call GitHub. Parser tests use JSON fixtures; UI tests inject a fake lister through an interface on `App`.
- Reusing `isolate` means exporting it from `internal/git`; the other option is duplicating ~10 lines in forge.
