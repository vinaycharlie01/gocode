# Architecture

The map of GoCode: what is where and which rules hold everywhere. A Go file's package comment names the upstream file it follows; that upstream file is the specification. Code is cited as a path plus a symbol, never a line number.

## What the app is

GoCode is VS Code 1.151.0 with the Electron main process, the DOM workbench and Monaco replaced by one native Go process drawn with Gio. Extensions stay JavaScript and run in VS Code's own extension host on Bun (Node as the control runtime), connected over upstream's `PersistentProtocol` framing and `rpcProtocol` messages. The Go side implements the `MainThread*Shape` interfaces of `src/vs/workbench/api/common/extHost.protocol.ts`.

Upstream is a checkout of the `1.151.0` tag in `upstream/` (or `VSCODE_SRC`), read and never edited (`internal/upstream/upstream.go::Source`). A change the port needs in upstream's extension host code is a diff in `port/patches`, applied to a copy at build time.

## Hexagon

Dependencies point inward. `internal/archtest/arch_test.go::TestImports` fails the build when they do not.

| Layer | Path | May import |
|---|---|---|
| base | `internal/base` | the standard library. Ports of `src/vs/base/common` helpers (`color`, `jsonc`). |
| domain | `internal/domain` | base. Pure data and rules: `layout` (part placement), `theme` (a loaded color theme). |
| ports | `internal/ports` | domain, base. Small interfaces the core consumes (`ports.FileReader`). |
| application | `internal/application` | ports, domain, base. Use cases: `theme` (load contributed themes), `workbench` (turn layout and theme into a scene). |
| adapters | `internal/adapters/inbound/gui`, `internal/adapters/outbound/*` | application and below. The only code that touches Gio, the disk, processes or sockets. |
| bootstrap | `internal/bootstrap` | everything. The composition root: builds adapters and services with constructor injection, no container or global registry. |
| cmd | `cmd/gocode` | bootstrap and the inbound adapter. Flags, `app.Main`. |
| tools | `port/tools` | upstream, base. Project automation: generators, the ledger check, the extension host bundle. |

Rules:

- Only `internal/adapters/inbound/gui` and `cmd/gocode` import `gioui.org`. The GUI draws a `workbench.Scene`; it does not decide sizes or colors.
- Sizes are upstream's CSS pixels, taken from upstream constants with the constant named in a comment (`internal/domain/layout/layout.go`). The GUI multiplies by the device scale and snaps edges as Chromium does (`gui.px`).
- The GUI event loop never waits for I/O or another process. Extension host, pty, search and disk work run on their own goroutines owned by an adapter, each with a context and a clear exit.
- Project automation is Go (`port/tools/...`), checked by `internal/archtest/arch_test.go::TestGoOnlyAutomation`. External programs (Bun, git, the user's shell in the terminal) are started from Go adapters with `os/exec` and direct arguments, never through `sh -c`.

## Extension host seam

- Framing: `internal/adapters/outbound/exthost/protocol/frame.go` (`ipc.net.ts` `ProtocolReader`, 13-byte header).
- Messages: `internal/adapters/outbound/exthost/protocol/rpc.go` (`rpcProtocol.ts` `MessageIO`, `MessageBuffer`).
- Proxy ids: `internal/adapters/outbound/exthost/protocol/proxyids_gen.go`, written by `port/tools/generate/genproxyids` from `extHost.protocol.ts` (creation order from 1, named by context key).
- Session: `protocol/persistent.go` (`PersistentProtocol`: message ids, acks, replay, pause, keep-alive, timeout). `Persistent.Run` owns the read goroutine and the keep-alive goroutine; both end when it returns.
- Process: `internal/adapters/outbound/exthost/host.go::Start` listens on a Unix socket, starts the runtime (Bun, or Node as the control) on `out-exthost/out/bootstrap-exthost.js` with `VSCODE_EXTHOST_IPC_HOOK`, and runs the handshake (Ready, init data from `initdata.go`, Initialized). `Host.Close` sends Terminate and kills after the grace time.
- Calls: `rpc.go::RPC` routes the host's requests to registered `MainThread*` handlers and matches replies to `Call`; `boot.go::Boot` sends the main-thread initialization and `$startExtensionHost` (`EagerManualStart`). Handlers for unported actors are stubs (ledger `seam/main-thread-actors`).
- The bundle: `go run ./port/tools/build/buildexthost` builds it from `upstream/src` and `port/patches/src-*.patch`. See ledger rows `seam/*`.

## Startup

1. `cmd/gocode/main.go::main` parses flags and calls `bootstrap.Workbench`.
2. `bootstrap.Workbench` finds upstream, loads the color theme `Dark 2026` (1.151.0's `ThemeSettingDefaults.COLOR_THEME_DARK`) from `extensions/theme-defaults` through `application/theme.LoadContributed`, and builds the `workbench.Workbench` with `layout.DefaultState`.
3. `gui.Run` opens a frameless 1440x900 window (`DEFAULT_WORKSPACE_WINDOW_SIZE`) and draws `Workbench.Scene` each frame.

## Concurrency

The rules and the patterns are in `docs/performance.md` ("Strict rules", "Goroutines and channels in GoCode"). In short: the GUI goroutine draws and drains result channels without blocking; every process, socket and disk operation runs on a goroutine an adapter owns, started by its `Run` or `Start` and ended before `Run` returns or `Close` returns. `Persistent.Run` owns the protocol's read, write and keep-alive goroutines; `RPC.Run` owns one goroutine per host request; `Host` owns the process wait.

## Tests

`go test ./...` runs everything that needs no GPU. `internal/adapters/inbound/gui` renders offscreen and skips when no GL context exists (run it under a display or Xvfb). Tests that read upstream skip when no checkout is found.
