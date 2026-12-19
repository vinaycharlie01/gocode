# GoCode agent instructions

GoCode is VS Code 1.151.0 rebuilt in Go (README.md). Upstream VS Code is a checkout in `upstream/` (`VSCODE_SRC`), never edited: upstream changes the port needs are `port/patches/*.patch`.

## Mission (owner, 2026-12-19, non-negotiable)

GoCode is a 1:1 recreation of Visual Studio Code 1.151.0: its complete experience, functionality, behavior, appearance and ecosystem, as closely as technically possible. It is not a simplified editor, not a VS Code-inspired or VS Code-like editor, and not a reduced-feature alternative. Never downgrade the mission to a basic editor or a simplified alternative, and never omit a feature to make development easier.

1. Visual, 1:1: the exact workbench layout, activity bar, primary and secondary side bars, Explorer, Search, Source Control, Run and Debug, Extensions, editor tabs and groups, the integrated terminal, status bar, Command Palette, menus and context menus, notifications, the Settings UI, keyboard shortcuts, light, dark and high-contrast themes, icons, spacing, typography, visual states, drag and drop, animations and transitions.
2. Functional, 1:1: the complete feature set, including text editing and document management, IntelliSense, syntax and semantic highlighting, completion, navigation, diagnostics, formatting, refactoring, debugging and breakpoints, terminal integration, Git, the diff and merge editors, search and replace, multi-cursor editing, snippets, tasks, user and workspace settings, profiles, remote development, accessibility, multi-root workspaces, file associations, custom commands and keybindings.
3. Ecosystem, 1:1: existing VS Code extensions run unchanged: VSIX packages, extension manifests, activation, the Extension API, extension settings and commands, debug adapters, language servers, color and icon themes, keybinding extensions, snippets, tasks. Compatibility is tested with real VS Code extensions (the built-in ones in `upstream/extensions`, and published ones), not with examples written for the test. `port/compatibility/api.md` is the API matrix (implemented, partial, unsupported), generated from upstream's `vscode.d.ts`.
4. Go: the application and its core systems are Go, the native GUI included. No Rust, Electron, React, TypeScript, JavaScript, Python or a web view in the application or its frontend. The one exception is the isolated Node-compatible extension runtime (upstream's own extension host on Bun), there only because genuine VS Code extensions need it; it never becomes the application's architecture or GUI. GoCode is never described as 100% Go while it ships that runtime.
5. Performance: measurably faster and lighter than both RSCode and Zed, on equivalent functionality and workloads, with complete 1:1 functionality kept. Never remove a feature, reduce functionality, weaken compatibility or tune a benchmark to get a better number (`docs/performance.md`). Stretch target (owner, 2026-12-19): 30 times faster than RSCode and Zed on every workload where it is technically achievable, with lower memory; a stretch target, reported honestly per workload with its measured ratio, never claimed without a reproducible benchmark. Goroutines, channels and bounded worker pools are the means, each with a measured reason, never concurrency for its own sake.
6. Acceptance: a feature is complete only when its behavior, interaction, compatibility and output match VS Code 1.151.0's, not when something similar exists. Every feature has a status and a compatibility test: a unit row in `port/ledger/units` and, for the API, a row in `port/compatibility/api.md`. A row is `verified` (or `implemented`) only with an automated parity test against VS Code's behavior, and, for anything drawn, a visual regression test against a VS Code 1.151.0 reference screenshot.
7. Platforms and quality: macOS, Linux and Windows. Every feature has unit, integration and GUI interaction tests, race detection, a goroutine leak test for every goroutine it starts, and a benchmark for its hot paths. No placeholder presented as complete, no ignored error, no knowingly broken build.

The ultimate objective: a 100% 1:1 VS Code experience, a Go-native architecture, and performance measured better than RSCode's and Zed's, pursuing 30 times where it is achievable.

## Session

Start every session by reading `port/ledger.md`, `port/notes.md`, `ARCHITECTURE.md`, `port/dependencies.md`, `docs/performance.md`, the recent `git log` and `git status`. Continue from what the ledger and the tests prove, never from memory of an earlier session.

## Agent tooling

Three tool sets are configured for this repository. Use them; they are part of how the port is built.

- **Serena** (`.mcp.json`, `.serena/project.yml`): symbol-level navigation and editing of the Go code through gopls. Call `initial_instructions` first, then read the `critical_info` memory (`.serena/memories/critical_info.md`). Use it for finding symbols, references and implementations of the ports, and for edits of whole symbols. It needs `gopls` on PATH (`go install golang.org/x/tools/gopls@latest`) and `uv`. Usage reporting is off (`SERENA_USAGE_REPORTING=false`), in line with the no-telemetry rule.
- **Samber `cc-skills-golang`** (plugin `cc-skills-golang@samber`, with `cc-skills@samber` for general workflow; `.claude/settings.json`): read the skill that covers the work before writing Go. At minimum: `golang-project-layout` and `golang-structs-interfaces` for a new package, `golang-error-handling` for every change, `golang-concurrency` and `golang-context` for goroutines, processes and sockets (the extension host, pty, watchers), `golang-testing` for tests, `golang-performance` and `golang-benchmark` for hot paths, `golang-security` for process spawning and file access, `golang-dependency-management` before adding a module.
- **ECC** (plugin `ecc@ecc`; rules in `.claude/rules/ecc/common` and `.claude/rules/ecc/golang`): use its agents for review and repair: `planner` before a multi-package change, `tdd-guide` when porting upstream tests, `go-reviewer` and `security-reviewer` on every diff before committing, `go-build-resolver` for build failures, `silent-failure-hunter` for swallowed errors.

Order when they disagree: the owner's message, then this file, then the ECC rules, then a skill. Name the disagreement in the report. Examples: Go-only automation overrides any skill's shell snippets; 1:1 with upstream tests overrides ECC's 80% coverage target.

The versions in use are recorded in `port/notes.md`, "Agent tooling". At the start of a session, check them against upstream (`git ls-remote`) and update the pins in the same commit when they moved.

Rules:

- Port 1:1: match upstream 1.151.0's behavior, look and tests, citing the upstream file in the package comment. A difference is a gap in a ledger unit row or an owner decision in `port/notes.md`. A row is `verified` only with the named check that passed.
- Performance (owner, 2026-12-19): faster and lighter than RSCode and Zed on every benchmark, at any engineering cost, never at the cost of a feature or of 1:1 behavior. The strict rules in `docs/performance.md` hold for every change: the GUI goroutine never waits, every goroutine has an owner, a context, an exit and a test that sees it exit, only the sender closes a channel, no lock across I/O or a channel send, bounded fan-out, no allocation per frame in steady state, a benchmark for every hot path with allocations reported, and `benchstat` numbers from before and after a change to one. Read it before touching a hot path, a goroutine or a channel.
- Hexagonal: dependencies point inward (`go test ./internal/archtest`). Only `internal/adapters/inbound/gui` and `cmd/gocode` import Gio. Wire services in `internal/bootstrap` with constructors; no globals, no service locator.
- Project automation is Go (`port/tools`, `go run ./port/tools/...`). No shell, Python or JavaScript scripts. External programs start from a Go adapter with direct arguments, never `sh -c`.
- Sizes, colors and durations come from upstream constants and CSS, named in a comment, never measured from screenshots.
- Follow Samber's `cc-skills-golang` skills for Go work (errors wrapped with `%w`, checked, logged or returned but not both; every goroutine with an owner, a context and an exit; table tests with named subtests).
- Every new dependency gets a row in `port/dependencies.md` after its license and transitive modules are read. The project is MIT.
- After a unit status change: `go run ./port/tools/ledger/ledgercheck`. After the protocol file changes upstream: `go run ./port/tools/generate/genproxyids`.
- Markdown: one paragraph per source line.
- Remove temporary files made while working. No credentials, personal data or internal host names in code, commits or docs.
