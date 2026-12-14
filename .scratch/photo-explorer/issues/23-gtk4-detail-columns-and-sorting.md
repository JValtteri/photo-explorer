# 23: GTK4 UI — profile columns, sorting and column chooser

**What to build:** Detail-list columns driven by the Folder's profile (Photo Folder / Regular Folder), with tri-state header sorting, a column chooser, reordering and persisted widths.

**Blocked by:** 21.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [ ] Columns come from `VisibleFields()`/`CurrentProfile()` and rebuild when the Folder's classification changes after metadata loads.
- [ ] Clicking a header calls `ClickFieldHeader` (ascending → descending → default) and shows the sort indicator; sort state persists across restarts.
- [ ] Right-click on the header opens a column chooser (checkable fields) using `SetProfileFields`; dragging column headers (or chooser up/down) reorders using `MoveProfileField`.
- [ ] Column widths are restored from `FieldWidth` and saved with `SetFieldWidth` when resized (debounced).
- [ ] Numeric fields are right-aligned; blank Metadata Fields stay blank.
- [ ] Metadata arriving asynchronously updates rows in place without losing selection or scroll position.
