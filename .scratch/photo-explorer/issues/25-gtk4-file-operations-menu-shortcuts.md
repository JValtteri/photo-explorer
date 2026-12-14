# 25: GTK4 UI — context menu, shortcuts and file operations

**What to build:** All file operations from the spec through a right-click menu and keyboard shortcuts, with the trash-unavailable confirmation as the only modal dialog.

**Blocked by:** 21.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [ ] Right-click on rows / empty space opens a `GtkPopoverMenu` (Open, New Folder, New File, Rename, Copy, Cut, Paste, Move to Trash, Properties-free) backed by `GAction`s, enabled per selection.
- [ ] Shortcuts: F2 rename, Delete trash, Ctrl+C/Ctrl+X/Ctrl+V (file clipboard interoperable with Dolphin/Nautilus, as in the prototype), Ctrl+Shift+N new Folder, Ctrl+A select all, Enter open.
- [ ] Rename and New Folder/File use inline editing or a small non-blocking popover, not a modal dialog.
- [ ] When the XDG trash is unavailable, a modal confirmation states the deletion is permanent and allows cancel (`DeleteConfirmation` in core).
- [ ] Errors are non-modal status messages; the list refreshes after each operation and keeps a sensible selection.
