# 26: GTK4 UI — preferences window

**What to build:** A preferences window for the four field profiles (columns and preview fields for Photo and Regular Folders).

**Blocked by:** 23, 24.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Opened from a menu button / Ctrl+, ; non-modal.
- [x] For each of the four profiles: add, remove and reorder fields; changes apply immediately to the open window and persist through the config adapter.
- [x] A "Restore defaults" action per profile matching the spec's defaults.

## Comments

- Agent (2026-12-14): Done in `prototypes/gotk4/prefs.go`. A main-menu button (right end of the toolbar) and Ctrl+, open a non-modal, transient Preferences window with one tab per field profile; each tab uses the column chooser's field editor (shared, now in `columns.go`) plus Restore defaults (spec default fields and order; widths are left alone). Column edits go through `Explorer.SetProfileFields/MoveProfileField`, preview edits through `PreviewPanel.SetFields/MoveField`; core unchanged. A preview-field edit re-renders the selection, since core has no fields-only refresh. `-smoke` covers all four profiles (core, stored config, live columns/preview) and passes on `test-data` and on a Regular Folder. Manual check 34 in `MANUAL-CHECKS.md` remains.
