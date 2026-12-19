# GoCode: critical info

GoCode is VS Code 1.151.0 rebuilt in Go, 1:1: the same behavior, look and tests as upstream `microsoft/vscode@1.151.0`. The workbench and the editor are drawn by Gio. Extensions run in upstream's own extension host on Bun, over upstream's PersistentProtocol and rpcProtocol.

Read first in every session: `AGENTS.md`, `port/ledger.md`, `port/notes.md`, `ARCHITECTURE.md`, then `git log` and `git status`.

- Upstream is `upstream/` (or `VSCODE_SRC`), read-only. Every Go file names its upstream file in its package comment, and ports that file's tests.
- The ledger is the truth: `port/ledger/units/*.md`, one row per upstream unit. A row is `verified` only with the named check that passed. After a change: `go run ./port/tools/ledger/ledgercheck`.
- Hexagonal: base <- domain <- ports <- application <- adapters <- bootstrap <- cmd. Only `internal/adapters/inbound/gui` and `cmd/gocode` import gioui.org. `go test ./internal/archtest` enforces it.
- Automation is Go only (`port/tools`). No shell, Python or JS scripts.
- Sizes and colors come from upstream constants and CSS, named in a comment.
- Tests: `go test ./...`. The GUI test needs a display (`Xvfb :99 &` then `DISPLAY=:99`).

Symbol work: use Serena's symbol tools (find symbol, references, replace symbol body) on `internal/` and `port/tools/`. `upstream/` is gitignored, so Serena does not index it: search it with grep.
