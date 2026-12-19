# GoCode

GoCode is VS Code 1.151.0 rebuilt as a native Go desktop app. The workbench and the editor are drawn by Go with [Gio](https://gioui.org); there is no Electron, no DOM and no Monaco. Extensions are meant to run unchanged in VS Code's own extension host on Bun, talking to the Go side over upstream's RPC protocol.

The target is 1:1 with upstream `microsoft/vscode@1.151.0`: the same behavior, look and tests. Progress is tracked unit by unit in the ledger, and nothing is called done until a named check proves it.

## Status

Milestone 1 (foundation) is in progress. The window opens and draws the workbench grid with 1.151.0's part sizes and the Dark 2026 theme's colors; there are no views, no editor and no extension host yet.

`go run ./port/tools/ledger/ledgercheck` prints the current counts. At the last update: 599 units, 2 verified, 4 ported, 7 stub, 586 todo.

## Build and run

Requirements: Go 1.24+, a checkout of upstream VS Code at the `1.151.0` tag, and on Linux the Gio build dependencies (`libwayland-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev`).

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
