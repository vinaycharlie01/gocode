# GoCode

GoCode is VS Code 1.151.0 rebuilt as a native Go desktop app. The workbench and the editor are drawn by Go with [Gio](https://gioui.org); there is no Electron, no DOM and no Monaco. Extensions are meant to run unchanged in VS Code's own extension host on Bun, talking to the Go side over upstream's RPC protocol.

The mission (owner, non-negotiable, AGENTS.md "Mission") is a complete 1:1 recreation of `microsoft/vscode@1.151.0`: the same layout, look, behavior, features and extension ecosystem, never a simplified or VS Code-like editor, and measurably faster and lighter than RSCode and Zed on equivalent workloads, with 30 times as the stretch target where it is achievable (docs/performance.md). Progress is tracked unit by unit in the ledger and API by API in `port/compatibility/api.md`, and nothing is called done until an automated parity test, and for anything drawn a visual regression test against VS Code 1.151.0, proves it.

## Status

Milestone 1 (foundation) is in progress. The window opens and draws the workbench grid with 1.151.0's part sizes and the Dark 2026 theme's colors. Upstream's own extension host is bundled with Bun and boots on Bun and Node over upstream's PersistentProtocol and RPC, and extension files load `vscode` with `import` and `require`. There are no views and no editor yet, and every API in the matrix is still `unsupported`.

`go run ./port/tools/ledger/ledgercheck` prints the current counts. At the last update: 617 units, 4 verified, 7 ported, 8 stub, 598 todo.

## Build and run

Requirements: Go 1.24+, a checkout of upstream VS Code at the `1.151.0` tag, and on Linux the Gio build dependencies (`libwayland-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev`), and for the extension host (`go run ./port/tools/build/buildexthost`) Bun, Node and `libkrb5-dev`.

```
git clone --branch 1.151.0 --depth 1 https://github.com/microsoft/vscode upstream   # or VSCODE_SRC=/path/to/checkout
go run ./cmd/gocode                         # open the window
go run ./cmd/gocode -screenshot out.png     # draw one frame offscreen
go test ./...                               # unit tests; GPU tests skip without a display
```

## Layout of the repository

- `cmd/gocode`: the binary and composition root entry.
- `internal/`: the hexagon. `domain` (pure data), `application` (use cases), `ports` (interfaces the core needs), `adapters` (GUI, disk, extension host), `base` (ported helpers of `src/vs/base`), `bootstrap` (wiring). Rules in [ARCHITECTURE.md](ARCHITECTURE.md).
- `port/`: the ledger, notes, dependency inventory and the Go tools that generate and check them.

License: MIT ([LICENSE](LICENSE), [NOTICE.md](NOTICE.md)).
