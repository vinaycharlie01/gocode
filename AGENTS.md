# GoCode agent instructions

GoCode is VS Code 1.151.0 rebuilt in Go (README.md). Upstream VS Code is a checkout in `upstream/` (`VSCODE_SRC`), never edited: upstream changes the port needs are `port/patches/*.patch`.

Start every session by reading `port/ledger.md`, `port/notes.md`, `ARCHITECTURE.md`, `port/dependencies.md`, the recent `git log` and `git status`. Continue from what the ledger and the tests prove, never from memory of an earlier session.

Rules:

- Port 1:1: match upstream 1.151.0's behavior, look and tests, citing the upstream file in the package comment. A difference is a gap in a ledger unit row or an owner decision in `port/notes.md`. A row is `verified` only with the named check that passed.
- Hexagonal: dependencies point inward (`go test ./internal/archtest`). Only `internal/adapters/inbound/gui` and `cmd/gocode` import Gio. Wire services in `internal/bootstrap` with constructors; no globals, no service locator.
- Project automation is Go (`port/tools`, `go run ./port/tools/...`). No shell, Python or JavaScript scripts. External programs start from a Go adapter with direct arguments, never `sh -c`.
- Sizes, colors and durations come from upstream constants and CSS, named in a comment, never measured from screenshots.
- Follow Samber's `cc-skills-golang` skills for Go work (errors wrapped with `%w`, checked, logged or returned but not both; every goroutine with an owner, a context and an exit; table tests with named subtests).
- Every new dependency gets a row in `port/dependencies.md` after its license and transitive modules are read. The project is MIT.
- After a unit status change: `go run ./port/tools/ledger/ledgercheck`. After the protocol file changes upstream: `go run ./port/tools/generate/genproxyids`.
- Markdown: one paragraph per source line.
- Remove temporary files made while working. No credentials, personal data or internal host names in code, commits or docs.
