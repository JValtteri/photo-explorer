# 22: GTK4 UI — collapsible folder tree

**What to build:** A collapsible folder tree on the left, like the Fyne UI's, that follows navigation and accepts drops.

**Blocked by:** 21.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Left pane in a `GtkPaned` with a `GtkListView` over a `GtkTreeListModel`, lazily loading children with `ChildFolders()`, with expanders and folder icons.
- [x] Roots: Home and / (and mounted GVfs locations if cheap); selecting a node navigates.
- [x] The tree expands and selects the current Folder after any navigation (breadcrumb, Back/Forward/Up, double-click).
- [ ] A toolbar button and shortcut (F9) collapse/restore the tree; visibility and width persisted through the config adapter if core/config supports it, otherwise noted as a follow-up.
- [ ] Dropping Entries on a tree node moves them (Ctrl = copy, external = copy) using the same single-drop-target approach as the detail list.

## Comments

- Agent: implemented in `prototypes/gotk4/tree.go` (lazy, async `ChildFolders` with in-place model updates; the detail list and tree share one `dropTarget(dropZone)` in `dnd.go`). `-smoke` verifies the first three boxes plus drop hit-testing and the toggle; F9 and real drops on tree rows remain for MANUAL-CHECKS steps 18–20.
- Follow-ups: core has no tree visibility/width preference (only preview panel state), so neither is persisted; GVfs mounts are not tree roots (each mount needs its own adapter/Explorer, not cheap); `core.ChildFolders` goes through `ListFolder`, which reads Photo metadata and overwrites the current Folder's Photo-Folder state and status, so it needs a lighter core call before the prototype wires the metadata adapter.
