# Tasks: PR status on the Branches view
Status: not started

- [ ] 1. Add the `gh` runner in `internal/forge`
  - edit: `internal/forge/forge.go` (new), `internal/git/proc_unix.go`, `internal/git/proc_other.go` | read: `internal/git/runner.go:59-110,193-207`, `internal/git/proc_unix.go:14-30`
  - contract: `type Client struct{ Dir string; Bin string }` (Bin defaults to "gh"); `func (c Client) run(ctx, args ...string) ([]byte, error)`; `var ErrUnavailable = errors.New("forge unavailable")`, returned for exec.ErrNotFound, exit codes that mean not authenticated, or "no git remotes"/"none of the git remotes" in stderr. Export `git.Isolate` (rename `isolate` and update its callers in runner.go). Env: cleaned env + `GH_PROMPT_DISABLED=1 NO_COLOR=1 GH_NO_UPDATE_NOTIFIER=1`; WaitDelay 3s.
  - done: `go test ./internal/forge ./internal/git -run 'TestRun|TestUnavailable'` (test: `Bin` pointed at a missing path → ErrUnavailable; a stub script on PATH in t.TempDir → output)

- [ ] 2. Parse PR JSON and choose one PR per branch
  - edit: `internal/forge/prs.go` (new), `internal/forge/prs_test.go`, `internal/forge/testdata/*.json` | read: `internal/git/tags_test.go:9-48`
  - contract: `type PR struct{ Number int; Title, URL, Branch string; State PRState; Draft bool; Review string; Checks CheckState }`; `PRState`: Open/Merged/Closed; `CheckState`: None/Pending/Pass/Fail; `func parsePRs(b []byte) (map[string]PR, error)`. Duplicates follow PLAN's open > merged > closed, then highest number. A rollup with any failure → Fail; else any pending → Pending; an empty rollup → None.
  - done: `go test ./internal/forge -run TestParsePRs` (fixtures: mixed CheckRun/StatusContext, draft, duplicate branch, empty list)

- [ ] 3. Add `ListPRs` and `OpenURL`
  - edit: `internal/forge/prs.go`, `internal/forge/open.go` (new) | read: task 1 `Client.run`
  - contract: `func (c Client) ListPRs(ctx) (map[string]PR, error)` runs the PLAN `gh pr list` command; `func OpenURL(url string) error` starts the OS opener detached (`cmd.Start`, no Wait, `Isolate`), rejects any URL without an `https://` prefix.
  - done: `go test ./internal/forge -run 'TestListPRs|TestOpenURL'` (stub `gh` script prints a fixture)

--- session cut: forge -> ui ---

- [ ] 4. Load PRs into the App
  - edit: `internal/ui/msgs.go`, `internal/ui/load.go`, `internal/ui/app.go` | read: `internal/ui/load.go:78-120,204-225`, `internal/ui/app.go:97-115,160-200`
  - contract: `type prLister interface{ ListPRs(context.Context) (map[string]forge.PR, error) }`; `App.forge prLister` (nil = off), set in `NewWithContext` unless `SetForge(false)` was called; `type prsMsg struct{ seq int; prs map[string]forge.PR; err error }`; `func (a *App) loadPRs() tea.Cmd` with its own seq; `onPRs` stores `a.br.prs` and keeps the last good map on error; ErrUnavailable sets `a.br.forgeOff = true` so later loads are skipped. Called from `refresh()` only when `a.auto` isn't ticking, i.e. from startup, `kRefresh` (`keys.go:303`) and `onOpDone` (`ops.go:114`) for fetch/pull/push.
  - done: `go test ./internal/ui -run TestPRLoad` (a fake lister counts calls: 1 at startup, +1 after `r`, +0 after an auto tick)

- [ ] 5. Draw PR pills in branch rows
  - edit: `internal/ui/branch_rows.go`, `internal/ui/theme.go`, `internal/ui/styles.go` | read: `internal/ui/branch_rows.go:52-76,121-153`, `internal/ui/log.go:219-224`, `internal/ui/theme.go:18-60,246-300`
  - contract: `badges(b)` (`branch_rows.go:64`) appends `prPill(pr)`: `#N` colored by state (open=green, draft=muted, merged=purple, closed=red) plus a checks glyph (✓ ✗ ●) from new `icons` entries, with ASCII fallbacks in mono/basic icon sets. Styles go only in theme.go.
  - done: `go test ./internal/ui -run TestBranchRowPR`

- [ ] 6. Show the PR in the detail pane and bind `o`
  - edit: `internal/ui/branches.go`, `internal/ui/keys.go`, `internal/ui/footer.go` | read: `internal/ui/branches.go:221-300`, `internal/ui/keys.go:167-180`, `internal/ui/footer.go:105-135`
  - contract: `branchDetail` adds a PR block (title, `#N state`, review, checks, URL) and puts the PR state in the detail key at `branches.go:226-227` so it redraws. `kOpenPR = key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open PR"))`, in the branches view only; it runs `forge.OpenURL` in a tea.Cmd → `opDoneMsg`-style info "opened #N", or info "no PR for <branch>". The footer hint shows only when the selected branch has a PR.
  - done: `go test ./internal/ui -run 'TestBranchDetailPR|TestOpenPRKey'` (stub `OpenURL` via a package var)

- [ ] 7. Add a palette action, help text, and the `--no-forge` flag
  - edit: `internal/ui/palette_actions.go`, `internal/ui/help.go`, `cmd/branchy/main.go` | read: `internal/ui/palette_actions.go:35-60,116-130`, `cmd/branchy/main.go:28-55`
  - contract: `add("Open pull request", kOpenPR, idle, selection)` plus an avail check "no PR for this branch"; `flag.Bool("no-forge", ...)` → `ui.SetForge(false)`.
  - done: `go test ./internal/ui -run TestPaletteActions && go build ./cmd/branchy`

## Fresh session
- [ ] 8. Docs: write `docs/decisions/0037-pr-status.md` from `git diff` + `PLAN.md`; add M42 to `docs/roadmap.md`; document `o` in `docs/keys.md:54-73`; add `internal/forge` to `docs/architecture.md`; add a forge section to `docs/conventions.md:3-17`; extend the CLAUDE.md hard rule to cover forge access
  - done: `gofmt -l . && go vet ./... && go test ./...`, and the ADR records any deviations from PLAN.md
