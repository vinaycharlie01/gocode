# Dependencies

Every module in `go.mod`, why it is there and its license. A new dependency gets a row here in the commit that adds it, after its license and transitive modules are read.

| Module | Version | Purpose | License | Why this one | Alternatives considered | Limits |
|---|---|---|---|---|---|---|
| gioui.org | v0.10.3 | Native window, input, GPU drawing (the GUI adapter only) | Unlicense OR MIT | Pure Go immediate-mode renderer with GL, Vulkan, Metal and Direct3D backends, offscreen rendering for screenshot tests, active releases | Fyne (widget toolkit, too high-level for pixel parity), go-gl + GLFW (no text or input stack), a custom Vulkan renderer (most control, most work) | Text shaping and font metrics differ from Chromium's; not yet measured against the reference |
| gioui.org/shader | v1.0.9 | Gio's compiled shaders (indirect) | Unlicense OR MIT | required by Gio | | |
| github.com/go-text/typesetting | v0.3.5 | Font parsing and shaping used by Gio (indirect) | Unlicense OR BSD-3-Clause | required by Gio | | |
| github.com/godbus/dbus/v5 | v5.2.2 | Linux IME through IBus in Gio (indirect) | BSD-2-Clause | required by Gio | | |
| golang.org/x/exp/shiny | 2025-04-08 | Gio's macOS/Windows helpers (indirect) | BSD-3-Clause | required by Gio | | |
| golang.org/x/image | v0.26.0 | Fonts and image formats in Gio (indirect) | BSD-3-Clause | required by Gio | | |
| golang.org/x/net | v0.48.0 | indirect via x/exp | BSD-3-Clause | | | |
| golang.org/x/sys | v0.39.0 | OS calls in Gio (indirect) | BSD-3-Clause | required by Gio | | |
| golang.org/x/text | v0.32.0 | Unicode tables in Gio (indirect) | BSD-3-Clause | required by Gio | | |

All licenses are compatible with distributing GoCode under MIT. Wu and Zed (GPL) are references for benchmarks only; no code from them is used.

## Extension host packages

`go run ./port/tools/build/buildexthost` installs, into `out-exthost/node_modules`, the npm packages upstream's bundled extension host imports, at the versions upstream 1.151.0's package.json names. They are upstream's own runtime dependencies, loaded by the host, not linked into the Go binary. The 13 direct packages: @vscode/iconv-lite-umd, @vscode/native-watchdog, @vscode/proxy-agent, @vscode/ripgrep-universal, @vscode/spdlog, @vscode/windows-process-tree, http-proxy-agent, https-proxy-agent, jschardet, kerberos, minimist, undici, vscode-regexpp. With their transitive packages there are 59 packages; their licenses were read from each package.json:

| License | Packages |
|---|---|
| MIT | 46 |
| ISC | 6 |
| Apache-2.0 | 3: detect-libc@2.1.2, kerberos@2.1.1, tunnel-agent@0.6.0 |
| BSD-3-Clause | 1: ieee754@1.2.1 |
| (MIT OR WTFPL), (BSD-2-Clause OR MIT OR Apache-2.0) | expand-template@2.0.3, rc@1.2.8, used under MIT |
| LGPL-2.1+ | jschardet@3.1.4 |

jschardet (encoding detection, loaded by `importAMDNodeModule`) is LGPL-2.1+, as in upstream VS Code, which ships it the same way. It stays compatible with an MIT GoCode as long as it remains an unmodified, separately replaceable module in node_modules: never bundle it into bootstrap-exthost.js and never patch it. The owner decides whether a release ships it (port/ledger.md, Decisions).

Every version is upstream's: buildexthost reads upstream's `pnpm-lock.yaml` (lockfileVersion 9.0), pins the direct packages to the versions it resolves, pins every package they pull in through `overrides` (upstream's nested `parent>child` overrides become npm's nested form), and after `bun install` fails unless each installed `name@version` is in the lock's closure and every required one is present. At 1.151.0: 61 locked packages, 59 installed (2 optional Windows packages skipped). Comparing the lock's sha512 integrity is open (seam/bun-runtime).
