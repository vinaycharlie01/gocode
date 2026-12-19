# Compatibility

The upstream feature and API inventory is the Units table (`port/ledger/units`), generated from the 1.151.0 tree so it is complete by construction rather than a hand-picked list; this file does not repeat it. Counts at 1.151.0:

| Area | Units | File |
|---|---|---|
| Extension host seam | 7 | `port/ledger/units/seam.md` |
| `MainThread*Shape` interfaces | 90 | `port/ledger/units/mainthread.md` |
| `src/vs/base` folders | 5 | `port/ledger/units/base.md` |
| `src/vs/platform` folders | 112 | `port/ledger/units/platform.md` |
| `src/vs/editor` and `editor/contrib` folders | 4 + 60 | `port/ledger/units/editor.md`, `editor-contrib.md` |
| Workbench parts, services, contributions | 14 + 97 + 107 | `port/ledger/units/workbench-*.md` |
| Built-in extensions | 96 | `port/ledger/units/extensions.md` |
| Cross-cutting checks | 7 | `port/ledger/units/checks.md` |

Finer inventories (every command id, setting, keybinding, menu id, contribution point and `ExtHost*` method) will be generated from upstream by Go tools under `port/tools/generate` as the milestones that need them start, as RSCode generates its default keybindings and settings dumps.

Known differences: none accepted. Every difference is a gap in a unit row.
