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
- Skills: Samber `cc-skills-golang` 2.0.1 (the local checkout `vinaycharlie01/cc-skills-golang`, commit 545e9d9) read for this session: project-layout, structs-interfaces, error-handling, concurrency, testing, dependency-injection. The `/plugin marketplace` commands are interactive Claude Code commands and were not run in this cloud session; the plugin update check is open.

## Go-only automation

Tools are Go commands under `port/tools`, run with `go run ./port/tools/<group>/<name>` from the repository root. The architecture test refuses shell, Python and JavaScript files and executable scripts. Bun is run only as the extension host runtime and, once it exists, by a Go command that bundles upstream's host.

## Next

1. Bundle upstream's extension host for Bun from `upstream/src` with patches (a Go command in `port/tools/build`), needing upstream's `node_modules` (`npm ci` in the reference checkout).
2. Go: listen on a Unix socket, spawn Bun with `VSCODE_EXTHOST_IPC_HOOK`, run the `PersistentProtocol` handshake and init data, `$startExtensionHost`, answer one `MainThread*` call and make one `ExtHost*` call (`seam/handshake`, `seam/init-data`), on Bun and on Node.
3. Reference screenshots of VS Code 1.151.0 at 1440x900 and a Go pixel diff (`look/screenshot-diff`).
4. Text buffer: port `pieceTreeTextBuffer` with its tests, then measure.
