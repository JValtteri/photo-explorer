# 17: Prototype a GTK4 (gotk4) UI to test ADR 0001

**What to build:** A small throwaway prototype that shows whether GTK4 through gotk4 handles the file-explorer interactions Fyne makes hard, so we can decide whether to replace ADR 0001.

**Type:** prototype

**Blocked by:** None.

**Status:** ready-for-agent

Fyne lacks widget-level drag and drop, drag-out to other apps, multi-selection in `widget.Table`, and file clipboard exchange with other file managers; `internal/ui/drop.go` and the `selectedRows` handling in `shell.go` work around this. ADR 0001 also says Fyne was chosen partly for cgo-free code, but Fyne and go-libraw both use cgo. GTK4's `ColumnView` and GIO may cover these needs natively, and GVfs may provide SFTP/WebDAV/SMB access for the future network-drive goal.

Build it under `prototypes/gotk4/` (or a branch), reusing `internal/core` unchanged. Do not touch the Fyne UI.

- [ ] A `Gtk.ColumnView` detail list of a real Folder, with sortable columns fed from core's sorting and multi-selection (Shift and Ctrl).
- [ ] Drag Entries onto a Folder row to move them, Ctrl-drag to copy, drop Files from Nautilus/Dolphin to copy, and drag Entries out of the app into another file manager.
- [ ] Copy in Nautilus then paste in the prototype, and the reverse (`x-special/gnome-copied-files` / `text/uri-list`).
- [ ] Trash an Entry through `g_file_trash`.
- [ ] List a Folder on a GVfs mount (`sftp://` or `davs://`) through `GFile`, and note how it would fit behind the `FileSystem` port.
- [ ] Record build time, binary size, runtime dependencies, gotk4 API pain points and an honest effort estimate for a full port in the Comments.
- [ ] Finish with a recommendation: keep Fyne (then correct ADR 0001's cgo-free claim) or write a new ADR that replaces 0001, along with the follow-up tickets that would need.
