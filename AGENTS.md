# GoCode agent instructions

GoCode is VS Code 1.151.0 rebuilt in Go (README.md). Upstream VS Code is a checkout in `upstream/` (`VSCODE_SRC`), never edited: upstream changes the port needs are `port/patches/*.patch`.

Start every session by reading `port/ledger.md`, `port/notes.md`, `ARCHITECTURE.md`, `port/dependencies.md`, the recent `git log` and `git status`. Continue from what the ledger and the tests prove, never from memory of an earlier session.

## Agent tooling

Three tool sets are configured for this repository. Use them; they are part of how the port is built.

- **Serena** (`.mcp.json`, `.serena/project.yml`): symbol-level navigation and editing of the Go code through gopls. Call `initial_instructions` first, then read the `critical_info` memory (`.serena/memories/critical_info.md`). Use it for finding symbols, references and implementations of the ports, and for edits of whole symbols. It needs `gopls` on PATH (`go install golang.org/x/tools/gopls@latest`) and `uv`. Usage reporting is off (`SERENA_USAGE_REPORTING=false`), in line with the no-telemetry rule.
- **Samber `cc-skills-golang`** (plugin `cc-skills-golang@samber`, with `cc-skills@samber` for general workflow; `.claude/settings.json`): read the skill that covers the work before writing Go. At minimum: `golang-project-layout` and `golang-structs-interfaces` for a new package, `golang-error-handling` for every change, `golang-concurrency` and `golang-context` for goroutines, processes and sockets (the extension host, pty, watchers), `golang-testing` for tests, `golang-performance` and `golang-benchmark` for hot paths, `golang-security` for process spawning and file access, `golang-dependency-management` before adding a module.
- **ECC** (plugin `ecc@ecc`; rules in `.claude/rules/ecc/common` and `.claude/rules/ecc/golang`): use its agents for review and repair: `planner` before a multi-package change, `tdd-guide` when porting upstream tests, `go-reviewer` and `security-reviewer` on every diff before committing, `go-build-resolver` for build failures, `silent-failure-hunter` for swallowed errors.

Order when they disagree: the owner's message, then this file, then the ECC rules, then a skill. Name the disagreement in the report. Examples: Go-only automation overrides any skill's shell snippets; 1:1 with upstream tests overrides ECC's 80% coverage target.

The versions in use are recorded in `port/notes.md`, "Agent tooling". At the start of a session, check them against upstream (`git ls-remote`) and update the pins in the same commit when they moved.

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
