# 26: GTK4 UI — preferences window

**What to build:** A preferences window for the four field profiles (columns and preview fields for Photo and Regular Folders).

**Blocked by:** 23, 24.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [ ] Opened from a menu button / Ctrl+, ; non-modal.
- [ ] For each of the four profiles: add, remove and reorder fields; changes apply immediately to the open window and persist through the config adapter.
- [ ] A "Restore defaults" action per profile matching the spec's defaults.
