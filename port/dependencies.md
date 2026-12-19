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
