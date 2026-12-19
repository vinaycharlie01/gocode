# Notes

Decisions, traps and findings behind the ledger, one section per topic or milestone. `grep -n '^## ' port/notes.md` lists the sections.

## Method

GoCode follows RSCode's method (`rokartur/rscode`, a Rust/GPUI port of the same VS Code release), translated to Go:

- Upstream is a read-only checkout of the tag. Every tool reads it through `VSCODE_SRC` or `upstream/` (`internal/upstream`). Upstream edits the port needs are diffs in `port/patches`, applied to a copy when the extension host is bundled.
- The Units table is generated from the upstream tree with the same unit list RSCode uses (seams, one row per `MainThread*Shape`, one per folder of `src/vs/base`, `src/vs/platform`, `src/vs/editor`, `src/vs/editor/contrib`, `workbench/browser/parts`, `workbench/services`, `workbench/contrib`, one per built-in extension, cross-cutting checks). At 1.151.0 that is 599 rows. RSCode's statuses are not copied: they describe Rust code; every GoCode row starts `todo`.
- Each Go file names its upstream file and ports its tests where they exist (`internal/base/color/color_test.go` holds every `parseHex` case of `color.test.ts`).
- Extensions run in upstream's own extension host, bundled from upstream `src/` with patches. RSCode found the Bun changes needed (CommonJS `vscode` module through `require.cache`, an ESM `Bun.plugin` rewrite, `--conditions=module-sync`, `--no-env-file`, no native watchdog, `Error.prepareStackTrace` as a plain property); GoCode will need the same host-side patches and has to rediscover each with a failing probe before writing it.

Differences from RSCode by the owner's brief: project automation is Go, not Bun scripts; the code is hexagonal (RSCode has one `Workbench` entity in one crate); the AI parts RSCode removed are pending an owner decision here (ledger "AI and chat").

## Upstream 1.151.0

- Tag `1.151.0` is b0a88f1ae0e77a6c2f8c67a67ff4f514ab307a97. The fork at `vinaycharlie01/vscode` is at 1.152.0 (main) and has no tags; the reference is a separate shallow clone of `microsoft/vscode` at the tag.
- Default color theme: `Dark 2026` (`workbenchThemeService.ts` `ThemeSettingDefaults.COLOR_THEME_DARK`), file `2026-dark.json`, which includes `dark_modern.json` -> `dark_plus.json` -> `dark_vs.json`.
- `workbench.modernUI` defaults to true. The classic part sizes still apply underneath (title bar 35, activity bar 48, status bar 22, tabs 35) but Modern UI changes tab rows to 32 (24 + 8 padding), scrollbars to 8 and pane headers to 28, and floats the side bar and panel as cards.
- Default window 1440x900 with a folder, 1200x800 empty (`window.ts`). Side bar default `min(300, width / 4)`, panel `height / 3`, panel hidden by default (`layout.ts` `initLayoutState`).

## Milestone 1: foundation

- Gio v0.10.3 is the renderer (Unlicense or MIT). It builds with cgo against Wayland, X11, EGL and Vulkan headers on Linux. In this container it renders through Mesa llvmpipe under Xvfb, offscreen with `gpu/headless` (`gui.Screenshot`) and on screen (`xwininfo` shows the 1440x900 "GoCode" window). Without a display, `eglInitialize` fails (0x3001) and the GPU test skips.
- Alternatives to compare before Gio is final (port/dependencies.md): a GPUI-like retained renderer on Vulkan written in Go, or Gio with a custom text pipeline. The open questions are text: Chromium's font metrics and subpixel positioning for the editor, IME, and whether Gio's per-frame ops rebuild stays under the frame budget for a 50k-line file. None measured yet.
- Theme loading follows `colorThemeData.ts` `_loadColorTheme`: the included file loads first so the including file wins, `"default"` deletes a color, a string that is not a color reads as red (`Color.fromHex`). A depth limit of 32 stops include cycles; upstream has none.
- JSON with comments: `internal/base/jsonc` blanks comments and trailing commas and uses `encoding/json`. Upstream's `json.ts` recovers from errors and returns a partial value; this port fails the parse. Sufficient for upstream's own files, a gap for user settings (ledger `base/common`).
- Proxy ids generated from `extHost.protocol.ts` are 172, the same table as RSCode's verified `proxy_ids.rs` (MainThreadCommands 10, ExtHostCommands 92, `MainThreadLanguageModelTools` created as `MainThreadChatSkills`).
- Skills: Samber `cc-skills-golang` 2.0.1 read for M1: project-layout, structs-interfaces, error-handling, concurrency, testing, dependency-injection. Tooling setup is in "Agent tooling".

## Milestone 1: extension host

- The bundle: `go run ./port/tools/build/buildexthost` copies `upstream/src` to `out-exthost/build`, applies `port/patches/src-*.patch`, adds the entry `src/bootstrap-exthost.ts` (product and package JSON inlined into `bootstrap-meta.ts`, as upstream's build does), runs `bun build --target=node --format=esm --packages=external`, then installs the packages the bundle imports at upstream's versions. 689 modules, 4.9 MB, about 3 s. Bun 1.4.4 here.
- Trap: `git apply` inside the GoCode checkout resolves paths against the repository and skips every file outside the current directory, with exit code 0. `applyPatch` stops repository discovery at the build directory (`GIT_CEILING_DIRECTORIES`) and fails on a "Skipped patch" line.
- Trap: Bun renames `require` in its output (`require6("@vscode/native-watchdog")`), so the import scan matches `require` plus digits, and `importAMDNodeModule(` for the UMD packages loaded from node_modules (iconv-lite-umd, jschardet).
- Native addons (spdlog, native-watchdog, windows-process-tree, kerberos) build in their postinstall with node-gyp; Bun runs a postinstall only for `trustedDependencies`, which the generated package.json lists.
- The connection is upstream's IPC-hook path (`extensionHostEnv.ts` IPCExtHostConnection, used by the server): main listens on a Unix socket named as `createRandomIPCHandle` names it, the host gets `VSCODE_EXTHOST_IPC_HOOK`, connects and sends Resume. Desktop VS Code uses a MessagePort instead, which a Go main cannot offer.
- `PersistentProtocol` (`protocol/persistent.go`) follows `ipc.net.ts`: send numbers Regular messages and acknowledges what came in, an Ack goes 2 s after the last received message, a gap asks for a replay at most every 10 s, a ReplayRequest resends what is unacknowledged, Pause holds writes until Resume, KeepAlive every 5 s, a 20 s unacknowledged-and-silent timeout ends the session. Reconnection is not ported (ledger `seam/framing`).
- Handshake (`host.go`, `_performHandshake`): Ready (one byte 2), the init data JSON, Initialized (one byte 1), each within 60 s; Close sends Terminate (one byte 3) and kills after `extensionHostGraceTimeMs` (6 s). Proven on node 22 and Bun 1.4.4 against upstream 1.151.0's own `extensionHostProcess` (`TestHandshake`).
- RPC (`rpc.go`, `rpcProtocol.ts`): every request is acknowledged before it runs, a missing actor answers upstream's "Unknown actor" error and a missing method "Unknown method", Cancel cancels the handler's context, Call matches replies by request id. Upstream spells the sid of MainThreadDialogs `MainThreadDiaglogs`; the error text keeps it.
- The host's first calls after Initialized: MainThreadLogger.$registerLogger, MainThreadWindow.$getInitialState, MainThreadCommands.$registerCommand, MainThreadTerminalService.$registerProcessSupport, MainThreadSearch.$registerTextSearchProvider, MainThreadTask.$registerSupportedExecutions and $registerTaskSystem, MainThreadChatSkills.$getTools. `$getInitialState` must answer `{isFocused, isActive}` and `$getTools` an array, or the host reports TypeErrors (RSCode found the same).
- `$startExtensionHost` resolves only after `$initializeWorkspace` (`_readyToStartExtensionHost`), so Boot sends `$initializeConfiguration`, `$initializeWorkspace(null, Editor, trusted)`, `$initializeTelemetryLevel(NONE, false)` and `$acceptEditorTabModel([])` first, as the main-thread customers do when they are created. `TestBoot` passes on node and Bun: one call answered in each direction.
- Bun needs three patches so far, each written for GoCode against upstream's file; RSCode's patches (Apache-2.0) were read for the approach, no text was copied. `src-extensionHostProcess-watchdog.patch`: Bun panics when `@vscode/native-watchdog` calls `uv_thread_create` (oven-sh/bun#18546); the 1 s parentPid poll still ends the host. `src-extHostExtensionService-bun.patch` and `src-extHostRequireInterceptor-registry.patch`: the `vscode` module on Bun, below.
- Bun 1.4.4, probed (`TestExtensionImportsVSCode` holds the result): the runtime `Bun.plugin` `onResolve` is never called for a bare specifier such as `'vscode'`; `onLoad` is, and an `import` of a `data:` URL works. `require()` never calls `Module._load`, which upstream's CommonJS interceptor overrides, but it calls `Module._resolveFilename` and reads `require.cache` (`Module._cache` is the same object). A CommonJS file loaded through an `onLoad` plugin comes back from `require()` with empty exports, so a plugin may match ES module files only.
- So on Bun: `require('vscode')` resolves, in `_resolveFilename`, to a synthetic `require.cache` entry holding what upstream's factory returns for the requiring extension; an ES module of an extension (`.mjs`, or `.js` in a `"type": "module"` package, and the ES module packages it depends on directly) has its `vscode` imports rewritten in `onLoad` to the same `data:` URL upstream's `module.registerHooks` resolve hook returns. Only `'vscode'` is rewritten, as upstream's hook does. A Bun filter is fixed once registered, so extensions added later get a plugin of their own.

## Agent tooling

Checked 2026-12-19: each local checkout was at its upstream head.

| Tool | Version | Pin | Configured in |
|---|---|---|---|
| Samber `cc-skills-golang` | 2.0.1 | samber/cc-skills-golang 545e9d9aaf00, through marketplace `samber/cc` 798628ffea78 | `.claude/settings.json` (`cc-skills-golang@samber`, `cc-skills@samber`) |
| ECC | 2.2.3 | affaan-m/ECC 794513ac4b18 | `.claude/settings.json` (`ecc@ecc`); rules copied to `.claude/rules/ecc` |
| Serena | 2.1.1.dev0 (after tag v2.1.0) | oraios/serena 15c49a362957, full hash in `.mcp.json` | `.mcp.json`, `.serena/project.yml` (language `go`) |
| gopls | latest at setup | `go install golang.org/x/tools/gopls@latest` | needed by Serena |

- Serena indexed the 30 Go files and passed `serena project health-check`. Over stdio, its MCP server answers `initialize` and lists `initial_instructions` and `serena_repl` (the claude-code context's REPL interface).
- Serena sends usage statistics to oraios-software.de on start unless `SERENA_USAGE_REPORTING=false` (src/serena/agent.py `send_usage_info`); `.mcp.json` sets it. This is GoCode's no-telemetry rule applied to its tools.
- Plugins declared in `.claude/settings.json` load when Claude Code starts in the repository and the folder is trusted; a session that was already running when the file was added does not have them.
- ECC rules are copied because plugins cannot ship rules (ECC README). `rules/golang/hooks.md` suggests gofmt, go vet and staticcheck hooks; not added yet, `go vet ./...` and `gofmt -l .` run by hand before each commit.

### Upstream's npm lock

- Upstream pins its npm packages in `pnpm-lock.yaml` (lockfileVersion 9.0): two YAML documents, the lock being the last one; there is no package-lock.json. `port/tools/internal/pnpmlock` reads the subset pnpm writes (root importer, snapshots, overrides) line by line and fails on any other line in those sections, so a format change is an error, not a silent skip. No YAML module was added for it.
- Bun's `overrides` pin a package by name across the tree. A name the closure holds at several versions (node-addon-api at 7.1.0 and 8.9.2) cannot be pinned that way; the post-install check catches a wrong one.
- Without upstream's own `kerberos@2.1.1>node-addon-api: 7.1.0` override, Bun installs node-addon-api 6.1.0 under kerberos (its `^6.1.0` range). Bun 1.4.4 honours npm's nested form `{"kerberos": {"node-addon-api": "7.1.0"}}` (probed with and without it), so buildexthost carries upstream's nested overrides across (`lock_pin.go`).
- With the locked prebuild-install 7.1.2, kerberos finds no prebuilt binary and builds from source, which needs the Kerberos headers: `libkrb5-dev` on Linux, as upstream's own CI installs (`.github/actions/install-linux-packages/packages.txt`).

### Extension scanner

- Built-in extensions are scanned as upstream's ExtensionsScanner scans system extensions: every folder with a package.json, JSON.parse of the manifest, the publisher defaulted to undefined_publisher, %key% replaced from package.nls.json (parsed as JSONC), validated (built-ins skip the engines.vscode check), deduplicated by id, invalid ones dropped, sorted by folder name. The description is toExtensionDescription with the manifest spread last.
- Implicit activation events depend on key order: upstream iterates `contributes` and each `views` object in insertion order. A Go map loses it, so the manifest decoder records those two orders while it parses.
- The validator tests read upstream's own extensionValidator.test.ts and run each assertion, so they follow upstream when the file changes. semver.valid is node-semver 5.5.0 (upstream's vendored semver.js); the expected answers were taken by running that file under Node.
- Measured (BenchmarkScanSystem, 96 built-ins, 1.7 MB of manifests and bundles, the 4 vCPU container): encoding/json plus a key-order pass took 36 ms with one goroutine and 19 ms with 4 workers. A one-pass decoder that builds the values and records the key order (decode.go, fuzzed against encoding/json for 700,000 inputs) is 2.7 times faster than encoding/json on typescript-language-features' manifest (445 µs against 1,209 µs) and brought the scan to 14 ms with one goroutine and 8.7 ms with 4 workers, with half the bytes allocated. The pool is GOMAXPROCS workers over an unbuffered channel of folder indexes; each result goes to its index, so the order needs no merge.
- Upstream caches scanned system extensions (systemExtensionsCachedScanner); GoCode does not yet. That cache is the next step for startup.

### Built-in extension build

- `go run ./port/tools/build/buildextensions` builds upstream's built-in extensions as the product build does (build/lib/extensions.ts): each esbuild.mts run with Bun in a staged copy, files listed by upstream's own vsce 4.1.1 (`vsce ls --no-dependencies`), package.json and JSON files rewritten with JSON.stringify's bytes (port/tools/internal/jsjson, compared with Node on every upstream manifest). 91 extensions, about 11 s with a warm Bun cache on the 4 vCPU container (bundling 3.3 s).
- Bun is not pnpm; the installs reach upstream's lock with: the hoisted linker, `--omit=peer` (upstream sets autoInstallPeers: false) and a second pass for the peers pnpm resolved (tslib), packageExtensions added as direct dependencies, `parent>child` and `parent@version` override keys for packages the lock holds at several versions, a flat `file:` override for keytar's mock (Bun ignores a nested one and refuses an absolute path), and removal after install for `-` overrides. Each form was probed with Bun 1.4.4 first; every install is then checked against the lock.
- With the result, 27 of the 30 extensions with code activate on Bun and Node. The first run showed typescript-language-features failing now and then: the empty tab model GoCode sent left window.tabGroups.activeTabGroup undefined, which upstream never sends (it skips zero groups); Boot now sends the one empty group of a new window.

## Go-only automation

Tools are Go commands under `port/tools`, run with `go run ./port/tools/<group>/<name>` from the repository root. The architecture test refuses shell, Python and JavaScript files and executable scripts. Bun is run only as the extension host runtime and, once it exists, by a Go command that bundles upstream's host.

## Next

1. The main-thread services the built-in extensions call at activation (`seam/main-thread-actors`): `go test ./internal/adapters/outbound/exthost -run TestActivateBuiltExtensions -v` lists the 46 methods with no actor; Workspace and SecretState first, which npm and microsoft-authentication need to activate, then appRoot in the init data for extension-editing.
2. A real-extension compatibility harness: load upstream's built-in extensions from `upstream/extensions` unchanged in the host, activate them, and record per API what they call, feeding `port/compatibility/api.md`.
3. Reference screenshots of VS Code 1.151.0 at 1440x900 and a Go pixel diff (`look/screenshot-diff`).
4. Text buffer: port `pieceTreeTextBuffer` with its tests, then measure.
