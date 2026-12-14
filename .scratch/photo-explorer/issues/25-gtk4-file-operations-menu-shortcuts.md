# 25: GTK4 UI — context menu, shortcuts and file operations

**What to build:** All file operations from the spec through a right-click menu and keyboard shortcuts, with the trash-unavailable confirmation as the only modal dialog.

**Blocked by:** 21.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Right-click on rows / empty space opens a `GtkPopoverMenu` (Open, New Folder, New File, Rename, Copy, Cut, Paste, Move to Trash) backed by `GAction`s, enabled per selection.
- [x] Shortcuts: F2 rename, Delete trash, Ctrl+C/Ctrl+X/Ctrl+V (file clipboard interoperable with Dolphin/Nautilus, as in the prototype), Ctrl+Shift+N new Folder, Ctrl+A select all, Enter open.
- [x] Rename and New Folder/File use inline editing or a small non-blocking popover, not a modal dialog.
- [x] When the XDG trash is unavailable, a modal confirmation states the deletion is permanent and allows cancel (`DeleteConfirmation` in core).
- [x] Errors are non-modal status messages; the list refreshes after each operation and keeps a sensible selection.

## Comments

- Agent (2026-12-14): Implemented in `prototypes/gotk4/ops.go`. Window `GAction`s (`win.open`, `new-folder`, `new-file`, `rename`, `copy`, `cut`, `paste`, `trash`, `select-all`) back a right-click `GtkPopoverMenu`, the toolbar buttons and the shortcuts (F2, Delete, Ctrl+C/X/V, Ctrl+Shift+N, Ctrl+Shift+F for New File as in the Fyne app, Ctrl+A, Enter; Enter on a multi-selection opens every selected File). Actions are enabled per selection; Paste follows the clipboard's formats. Rename/New use a small autohide popover (Rename preselects the stem). The only modal is the permanent-delete confirmation passed to `core.Explorer.Delete` as its `DeleteConfirmation`. Every operation refreshes the list (also on error), errors go to the status bar, and the new/renamed/pasted Entries, or after Delete the next row, end up selected. Core and adapters unchanged. `-smoke` covers all of it in a throwaway Folder under `$TMPDIR` (with TMPDIR on tmpfs it also cancels and then accepts the confirmation); it cannot check the stem selection or a real clipboard paste without real input, so MANUAL-CHECKS.md steps 30-33 remain for a human.
