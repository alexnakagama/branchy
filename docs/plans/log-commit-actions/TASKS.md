# Tasks: Log commit actions (M38)
Status: not started

- [ ] 1. Add `Revert` and let Continue/Skip handle a revert
  - edit: `internal/git/revert.go` (new), `internal/git/operation.go`, `internal/git/revert_test.go` (new) | read: `internal/git/cherrypick.go:79-119`, `internal/git/operation.go:10-100`
  - contract: `func (r Runner) Revert(ctx context.Context, wantHead, hash string) error`. Stale HEAD → `ErrPreviewStale`; runs `preflight`; refuses a merge (`rev-list --parents -n1`); runs `revert --no-edit --end-of-options <hash>`. `Continue`/`Skip` accept `OpRevert`.
  - done: `go test ./internal/git -run 'TestRevert|TestContinue|TestSkip'` (cover clean revert, conflict → `InProgress==OpRevert`, continue, skip, merge refused, stale HEAD)

- [ ] 2. Generalise reset to four modes
  - edit: `internal/git/reset.go` (new; move the body from `internal/git/reflog.go:120-167`), `internal/git/reflog.go`, `internal/git/reset_test.go` (new) | read: `internal/git/reflog_test.go:144-200`
  - contract: `type ResetMode string` (`ResetSoft="soft"`, `ResetMixed="mixed"`, `ResetKeep="keep"`, `ResetHard="hard"`); `func (r Runner) Reset(ctx context.Context, mode ResetMode, wantBranch, wantHead, target string) error` keeps all ResetKeep refusals; `ResetKeep(...)` calls `Reset(ctx, ResetKeep, ...)`.
  - done: `go test ./internal/git -run 'TestReset'` (existing ResetKeep tests stay green; add soft keeps index, mixed unstages, hard discards tracked changes)

- [ ] 3. Add detached checkout
  - edit: `internal/git/branch_actions.go`, `internal/git/branch_actions_test.go` | read: `internal/git/branch_actions.go:51-58`
  - contract: `func (r Runner) CheckoutDetached(ctx context.Context, hash string) error`. Refuses an op in progress; resolves `hash` as a commit; runs `switch --detach --end-of-options <hash>`.
  - done: `go test ./internal/git -run TestCheckoutDetached`

--- session cut: git -> ui ---

- [ ] 4. Add a single-select `Choice` component and modal hook
  - edit: `internal/ui/components/choice.go` (new), `internal/ui/components/components_test.go`, `internal/ui/modal.go` | read: `internal/ui/components/checklist.go:27-120`, `internal/ui/modal.go:10-45`
  - contract: `type ChoiceItem struct{ Label, Hint string }`; `NewChoice(title string, items []ChoiceItem) Choice`; `Update(tea.KeyPressMsg) (Choice, Result)` (j/k, enter accepts, esc cancels); `Selected() int`; `View(t Theme, width, height int) string`. `modal` gets `choice *components.Choice` and `acceptChoice func(int) tea.Cmd`; `func (a *App) openChoice(title string, items []components.ChoiceItem, onPick func(int) tea.Cmd) tea.Cmd` (guardBusy first). Wire it into modal update/render where checklist is.
  - done: `go test ./internal/ui/components -run TestChoice && go test ./internal/ui -run TestModal`

- [ ] 5. Let the UI continue and skip a revert
  - edit: `internal/ui/integrate.go`, `internal/ui/integrate_test.go` | read: `internal/ui/integrate.go:200-280`
  - contract: `continueRefusal` allows `OpRevert`; `skipRefusal` allows `OpRevert` and its text becomes "skip only applies to a rebase, cherry-pick or revert in progress". The banner/footer `C`/`S`/`X` show for a revert.
  - done: `go test ./internal/ui -run 'TestContinueRefusal|TestSkipRefusal'`

- [ ] 6. Log: revert (`V`) and cherry-pick (`K`)
  - edit: `internal/ui/logactions.go` (new), `internal/ui/log.go`, `internal/ui/keys.go` | read: `internal/ui/log.go:43-80,235-240,313-335`, `internal/ui/integrate.go:34-51`, `internal/ui/cherrypick.go:127-170`, `internal/ui/ops.go:17-70`
  - contract: `kRevert = key.NewBinding(key.WithKeys("V"))`; `func (v *logView) selectedRow() (graphRow, bool)` (or whatever the row type is) for `Parents`; `func logActRefusal(kind string, parents int, st git.Status, op git.Operation) string` = integrateRefusal + "can't <kind> a merge commit"; `V`/`K` → `a.confirm(text, false, …)` → `a.mutate("revert <short>"|"cherry-pick <short>", localTimeout, …)` with `wantHead` taken when the confirm opens.
  - done: `go test ./internal/ui -run 'TestLogActRefusal'`

- [ ] 7. Log: reset (`R`) and checkout detached (`o`) (after: 4, 6)
  - edit: `internal/ui/logactions.go`, `internal/ui/log.go`, `internal/ui/keys.go` | read: `internal/ui/reflog.go:280-320`
  - contract: `R` → `openChoice("Reset <branch> to <short>", soft/mixed/keep/hard with hints)` → confirm (all modes default Cancel, hard `destructive=true`, with text "DISCARDS uncommitted changes" when there are tracked changes; every confirm ends with "the old tip stays in Reflog") → `g.Reset(mode, branch, head, hash)`. `kCheckoutDetached = key.NewBinding(key.WithKeys("o"))` → confirm explaining detached HEAD → `g.CheckoutDetached`. Both refuse while busy or with an op in progress; reset also refuses on a detached or unborn HEAD.
  - done: `go test ./internal/ui -run 'TestLogReset|TestLogCheckout'`

- [ ] 8. Palette entries and help text
  - edit: `internal/ui/palette_actions.go:155-162`, `internal/ui/keys.go` (Log help block ~102-108), `internal/ui/palette_actions_test.go`
  - contract: add "Revert commit" kRevert, "Cherry-pick onto HEAD" kPick, "Reset current branch here" kReset, "Check out commit (detached)" kCheckoutDetached, all `idle, selection`.
  - done: `go test ./internal/ui -run 'TestPalette|TestHelp'`

- [ ] 9. Flow tests against temp repos
  - edit: `internal/ui/logactions_flow_test.go` (new) | read: `internal/ui/cherrypick_flow_test.go:16-60,138-200`, `internal/ui/reflog_test.go:151-260`
  - contract: revert clean; revert conflict → `C` continue / `S` skip / `X` abort; merge refused; cherry-pick lands on HEAD; reset each mode (hard defaults to Cancel); stale HEAD after the confirm is refused; detached checkout moves HEAD.
  - done: `go test ./internal/ui -run TestLogAct`

## Fresh session
- [ ] 10. Docs: Log table in `docs/keys.md` (~132-146), M38 in `docs/roadmap.md`, `docs/architecture.md` (Choice component, Revert op), then write `docs/decisions/0033-log-commit-actions.md` from `git diff` + `PLAN.md`
  - done: `gofmt -l . && go vet ./... && go test ./...` green; the ADR records shipped behavior and any deviations
