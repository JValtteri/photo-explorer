# 23: GTK4 UI — profile columns, sorting and column chooser

**What to build:** Detail-list columns driven by the Folder's profile (Photo Folder / Regular Folder), with tri-state header sorting, a column chooser, reordering and persisted widths.

**Blocked by:** 21.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Columns come from `VisibleFields()`/`CurrentProfile()` and rebuild when the Folder's classification changes after metadata loads.
- [x] Clicking a header calls `ClickFieldHeader` (ascending → descending → default) and shows the sort indicator; sort state persists across restarts.
- [x] Right-click on the header opens a column chooser (checkable fields) using `SetProfileFields`; dragging column headers (or chooser up/down) reorders using `MoveProfileField`.
- [x] Column widths are restored from `FieldWidth` and saved with `SetFieldWidth` when resized (debounced).
- [x] Numeric fields are right-aligned; blank Metadata Fields stay blank.
- [x] Metadata arriving asynchronously updates rows in place without losing selection or scroll position.

## Comments

**Agent (2026-12-14):** Done in `prototypes/gotk4/columns.go` (+ `detail.go`, `main.go`). The prototype now builds its Explorer with the XDG Configuration adapter and the metadata adapter (4 workers), so it shares preferences with the Fyne app and needs LibRaw headers for a cold cgo build (or `-tags ci` for EXIF-only; see MANUAL-CHECKS). Columns are rebuilt from `VisibleFields()`/`CurrentProfile()` on every listing whose profile or fields differ, so a Folder that turns into a Photo Folder on Refresh switches columns. Header clicks go to `ClickFieldHeader` and the GTK arrow is reset to core's state (so the third click clears it). Right-click on the header opens a chooser popover (`SetProfileFields`, up/down via `MoveProfileField`); GTK's own header drag is written back as single-step `MoveProfileField` calls. Widths come from `FieldWidth` and are saved with `SetFieldWidth` 500 ms after resizing stops. `-smoke` covers all of this, including a restart check with a second Explorer on the same config, and passes on `test-data/` (Photo Folder) and on a Regular Folder with a Photo subfolder (profile switch on navigation). Manual checks 21–24 added.

Last box left open: core has no asynchronous metadata delivery. `ListFolder` reads Photo metadata before it returns, so there is nothing that arrives later to apply. What the prototype does: when a listing of the same Folder has the same Entries in the same order (Refresh, or a re-read after metadata changed), bound cells are rebound in place without touching the model, so selection and scroll stay (smoke-checked); other same-Folder updates keep selection and restore the scroll position. Real streaming would need a core API (for example a listing callback or a metadata-updated event) — not added, per the "drive core unchanged" rule.

**Agent (2026-12-14):** Last box done by ticket 29: core now streams Photo metadata after the listing (`OnMetadataChanged`), and the prototype applies it in place through `applyMetadata` in `detail.go` (manual check 35).
