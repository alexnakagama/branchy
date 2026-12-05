# Conventions

> Planned; update as code lands. TODO(verify) once the build steps are implemented.

## Talking to git
- Always via `internal/git`'s runner. Pass `context.Context` so long ops can be cancelled.
- Machine-readable output only: `status --porcelain=v2 -z --branch`, `for-each-ref --format=...`, `log --format=...` with `%x1f` between fields and `%x1e` between records.
- Commit messages go through stdin (`git commit -F -`), never interpolated into args.
- Branch names from user input are validated with `git check-ref-format --branch` and passed as separate args.

## Errors
- Git functions return `error` wrapping git's trimmed stderr. The UI shows it in the status bar; it never panics or exits on a git error.

## UI
- Key bindings live in `internal/ui/keys.go` as `key.Binding`s with help text, so `?` help stays accurate.
- Colors and styles live only in `internal/ui/styles.go`.
- Views don't cache git state they can re-read; a refresh replaces it.

## Tests
- Parsers: table-driven tests on fixture strings (empty repo, detached HEAD, no upstream, renames, paths with spaces/newlines).
- Actions: integration tests that `git init` in `t.TempDir()`, set `user.name`/`user.email` locally, and assert results via the parsers.
- UI: test model `Update` logic with synthetic messages where practical; no snapshot tests for now.
