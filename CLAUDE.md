# branchy

A branch-centric git TUI. Branches are the home screen; status/staging, commit, log and fetch/pull/push are secondary views.

## Stack
- Go 1.27, module `github.com/alexnakagama/branchy`
- Bubble Tea, Bubbles, Lip Gloss, all v2 via `charm.land/.../v2` (ADR 0003). Never import the v1 `github.com/charmbracelet` paths.
- The `git` CLI, run as a subprocess. No go-git.

## Commands
```sh
go build ./...                      # build
go run ./cmd/branchy -C <repo-dir>  # run against a repo
go test ./...                       # tests (parsers + temp-repo integration)
go vet ./...                        # static checks
gofmt -l .                          # must print nothing
```
Verify before calling work done: `gofmt -l . && go vet ./... && go test ./...`

## Hard rules
- All git access goes through `internal/git` (the runner), and all forge (GitHub, `gh`) access through `internal/forge`. UI code never calls `exec` directly.
- Git and forge calls run inside `tea.Cmd`s and report back as messages. Never block in `Update` or `View`.
- Parse machine formats only (`--porcelain=v2 -z`, `--format` with `%x1f`/`%x1e` separators), with `LC_ALL=C`.
- Every parser has a fixture-based test.
- Destructive actions (delete branch, discard changes, force push) need a confirm modal.

## Workflow
- Plan before large changes; keep diffs small and focused.
- Write or update tests with the change; run the verify command above.
- Keep `docs/` in step with the code when structure or conventions change.
- Don't commit unless asked.

## Docs
- [docs/architecture.md](docs/architecture.md): packages, message flow, views
- [docs/conventions.md](docs/conventions.md): parsing, errors, keys, styles, tests
- [docs/keys.md](docs/keys.md): key map
- [docs/roadmap.md](docs/roadmap.md): milestones, MVP scope
- [docs/decisions/](docs/decisions/): ADRs
