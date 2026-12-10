# 0037: Pull request status on Branches (M42)

Status: accepted (2026-12-10), implemented.

## Decision
Each local branch with a GitHub pull request shows it as a pill (`#N` plus a CI glyph) in the Branches list and as a block in the detail pane; `o` opens it in the browser.

1. **A new package, `internal/forge`, runs `gh`**, so `internal/git` stays git-only and authentication is `gh`'s job. It reuses the runner's environment and process isolation (`git.CleanEnv`, `git.Isolate`).
2. **One call per load**: `gh pr list --state all --limit 200 --json ...`, matched to branches by head branch name. When several PRs share a branch: open over merged over closed, then the highest number.
3. **Check results are folded** from both kinds of `statusCheckRollup` item (CheckRun and StatusContext): any failure is failing, else any pending is pending; no checks shows no glyph.
4. **Loaded at startup, on `r` and after fetch, pull and push**, never by auto-refresh or a local operation: the API is slow and rate-limited. It is a load of its own (`loadPRs`/`prsMsg`, with its own sequence number), so the branch list never waits for it.
5. **A failure is never shown as an error.** The last good PRs stay on screen. `forge.ErrUnavailable` (no `gh`, not logged in, no GitHub remote) clears them and stops asking for the rest of the session. A call is limited to 10 seconds, and a timeout is an ordinary failure.
6. **`--no-forge` turns it off.** A flag rather than a `BRANCHY_*` variable, by the user's choice.
7. **`o` opens only `https://` URLs**, with `xdg-open`, `open` or `rundll32`, and doesn't wait for the browser.

## Deviations from the plan
- `loadPRs` is called from `Init`, `r` and `onOpDone`, not from `refresh`, which auto-refresh, focus changes and local operations also use.
- `git.CleanEnv` was exported along with `git.Isolate`.
- `o` reports through its own `openedMsg`: an `opDoneMsg` would refresh and clear the busy lock.
- `OpenURL` reaps the opener in a goroutine, so it leaves no zombie.
- There is no ASCII icon set, so both icon sets use `✓ ✗ ●`. Without colors the pill spells out `draft`, `merged` or `closed`.

## Rejected
- Calling the GitHub API directly: it would need its own token handling.
- Polling on a timer: it spends the rate limit while nothing is happening.

## Cost and limits
- GitHub only.
- PRs older than the newest 200 show no pill.
- Matching is by name only: the local branch must be named like the PR's head, and a fork's PR from a branch of the same name matches too.
- After logging in to `gh`, branchy must be restarted.
- Deleting a branch on the remote doesn't reload the PRs; `r` does.
