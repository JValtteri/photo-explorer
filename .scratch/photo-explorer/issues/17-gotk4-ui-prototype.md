# 17: Prototype a GTK4 (gotk4) UI to test ADR 0001

**What to build:** A small throwaway prototype that shows whether GTK4 through gotk4 handles the file-explorer interactions Fyne makes hard, so we can decide whether to replace ADR 0001.

**Type:** prototype

**Blocked by:** None.

**Status:** ready-for-human

Fyne lacks widget-level drag and drop, drag-out to other apps, multi-selection in `widget.Table`, and file clipboard exchange with other file managers; `internal/ui/drop.go` and the `selectedRows` handling in `shell.go` work around this. ADR 0001 also says Fyne was chosen partly for cgo-free code, but Fyne and go-libraw both use cgo. GTK4's `ColumnView` and GIO may cover these needs natively, and GVfs may provide SFTP/WebDAV/SMB access for the future network-drive goal.

Build it under `prototypes/gotk4/` (or a branch), reusing `internal/core` unchanged. Do not touch the Fyne UI.

- [ ] A `Gtk.ColumnView` detail list of a real Folder, with sortable columns fed from core's sorting and multi-selection (Shift and Ctrl).
- [ ] Drag Entries onto a Folder row to move them, Ctrl-drag to copy, drop Files from Nautilus/Dolphin to copy, and drag Entries out of the app into another file manager.
- [ ] Copy in Nautilus then paste in the prototype, and the reverse (`x-special/gnome-copied-files` / `text/uri-list`).
- [x] Trash an Entry through `g_file_trash`.
- [ ] List a Folder on a GVfs mount (`sftp://` or `davs://`) through `GFile`, and note how it would fit behind the `FileSystem` port.
- [x] Record build time, binary size, runtime dependencies, gotk4 API pain points and an honest effort estimate for a full port in the Comments.
- [ ] Finish with a recommendation: keep Fyne (then correct ADR 0001's cgo-free claim) or write a new ADR that replaces 0001, along with the follow-up tickets that would need.

## Comments

**Agent prototype pass (2026-12-14).** The code is in `prototypes/gotk4/`, as its own Go module (`replace github.com/jvaltteri/photo-explorer => ../..`). Go's internal-package rule allows the import, because the module path `github.com/jvaltteri/photo-explorer/prototypes/gotk4` sits under the main module path. The repo root's `go build ./...` and `go test -tags ci ./...` never descend into the prototype, and both still pass. `internal/core` is unchanged. The prototype drives `core.Explorer` (Open, Navigate, Up, Refresh, Drop, Copy, Move, Delete) and `core.SortEntries` through a new GIO-backed `core.FileSystem` adapter (`giofs.go`). To run it, and for the hands-on checks, see `prototypes/gotk4/MANUAL-CHECKS.md`.

What the automated checks verified:
- `go test` in the prototype module passes. It covers URI and path mapping, the `text/uri-list` and `x-special/gnome-copied-files` formats, and the GIO adapter through `core.Explorer`: listing, recursive copy and move, refusal to move a Folder into itself, `OpenRandom`, and Delete going to `g_file_trash`. The trash test uses a throwaway `XDG_DATA_HOME`, and the files and `.trashinfo` are written there.
- `-smoke` against the live KDE Wayland session prints SMOKE PASS. It covers ColumnView header sorting through `SortByColumn` (Name desc, Size asc, Modified desc, then back to default), with the row order checked against `core.SortEntries`. It also checks multi-selection: two items selected without unselecting the rest, the selection kept across a re-sort, and select-all. A clipboard cut round trip goes through the display server, which offers `GdkFileList`, `text/uri-list`, `x-special/gnome-copied-files`, `application/x-kde-cutselection` and `text/plain`. That clipboard read came from the same process; exchange with Dolphin or Nautilus is not verified.
- The following are not verified and are left for the user (MANUAL-CHECKS steps 3–12): Shift and Ctrl clicks with the mouse, every drag gesture (internal move, Ctrl-copy, drop-in from Dolphin, drag-out), clipboard exchange with another file manager, and listing a real `sftp://` or `davs://` location (there is no server here; the GtkMountOperation password path is written but has not been run). Ctrl-copy versus move during an internal drag is the riskiest item. It is decided in `dropAction` from `CurrentEventState`, and on Wayland the compositor negotiates the action, so the `drop:` log line records both what was chosen and what was offered.

Measurements (8-core machine, Go 1.26, GTK 4.18.6, GLib 2.84.4):
- **Build time:** cold (empty GOCACHE) 10 min 37 s wall, 12 min 53 s CPU. Almost all of it is a single serial `cc1` compiling the cgo for gotk4's `gtk/v4` (about 130k-line `gtk.go`), so more cores barely help. A warm rebuild takes about 5 s, and `go test` with a warm cache about 7 s. CI needs a persisted GOCACHE, or every run costs more than 10 minutes.
- **Binary size:** 18.5 MB unstripped, for the prototype only: no metadata, preview or LibRaw. For comparison, the Fyne release binary with static LibRaw is 22 MB.
- **Runtime deps:** 70 shared libraries in `ldd`. These include libgtk-4.so.1, glib, gio and gobject 2.0, pango and pangocairo, cairo and cairo-gobject, gdk-pixbuf, graphene, harfbuzz, epoxy, vulkan, wayland-client and wayland-egl, and X11. A GTK4 port makes GTK ≥ 4.14 a hard runtime requirement, which is fine on Debian 13, Ubuntu 24.04+ and Fedora 40+, but it rules out a single static tarball. For Flatpak, the GNOME runtime ships it. Build deps are `libgtk-4-dev` and `libglib2.0-dev`, plus either `libgirepository1.0-dev` or the shim `.pc` file (see the pain points).

gotk4 pain points found:
1. **Version coupling to the distro.** gotk4 v0.4.0 and v0.4.1 (the latest) are generated against GLib 2.86 and fail to compile on Debian 13's GLib 2.84 (`g_get_monotonic_time_ns` and similar). The prototype pins v0.3.1. Either the app's minimum distro tracks gotk4's generation baseline, or we stay on old bindings.
2. `core/gerror` lists `gobject-introspection-1.0` in its pkg-config line but only uses glib headers. Without `libgirepository1.0-dev` the build fails; `prototypes/gotk4/pkgconfig/` holds a shim `.pc` file.
3. **Runtime panic on type mismatch.** GTK ≥ 4.12 passes ColumnView factories a `GtkColumnViewCell`, which gotk4 wraps as a Go type unrelated to `*gtk.ListItem`, so the obvious `obj.Cast().(*gtk.ListItem)` panics at runtime. The fix is a small interface. Expect more of these where the GTK class hierarchy and the Go types diverge.
4. **Missing functions.** `g_file_copy` and `g_file_move` are not generated, because their progress callbacks are skipped. The prototype calls them through about 15 lines of its own cgo. Any progress UI for long copies would need more hand-written cgo.
5. No setter for a boxed GValue, so a `GdkFileList` cannot easily be put in a content provider. Bytes providers (`text/uri-list` and others) work instead, and GTK deserialises them back into `GdkFileList` on drop.
6. **Sort-state mismatch.** ColumnView sorting is designed around `GtkSorter` and `GtkSortListModel`. To keep core as the source of the order, each column gets a no-op `CustomSorter` and the app listens to `ColumnViewSorter` changes, then re-splices the model and restores the selection. It works, but header clicks only cycle ascending and descending; core's third, default state needs another affordance.
7. **Threading by hand.** All GTK calls must stay on the main loop, so every core call runs in a goroutine and returns through `glib.IdleAdd`. GTK does not enforce this; mistakes crash at runtime instead of failing to compile.
8. Minor: the model is a `StringList` of paths plus a Go map, because subclassing GObject for typed rows is heavy in gotk4. `go vet` flags the `uintptr`→`unsafe.Pointer` conversion from `Native()`.

On the positive side, `MultiSelection` (with Shift and Ctrl built in), per-row `DragSource`/`DropTarget`, `GdkClipboard` and `g_file_trash` together came to about 600 lines including the adapter. Most of the workarounds in `internal/ui` (`drop.go`, `selectedRows`) would disappear.

**GVfs behind the `FileSystem` port** (`giofs.go`). This is a single `core.FileSystem` adapter implemented with GIO (`EnumerateChildren`, `QueryInfo`, `Read`/`Seek` for `OpenRandom`, `g_file_copy`/`g_file_move`, `g_file_trash`, `MakeDirectory`, `SetDisplayName`). It serves local Folders and any GVfs scheme (sftp, davs, smb), so one adapter could replace `localfs` and also provide the network-drive adapter that ADR 0003 anticipates. There is one wrinkle. Core runs `path.Clean` and `path.Dir` on Folder strings, so `sftp://host/dir` would become `sftp:/host/dir`. The adapter is therefore rooted per mount (`root = "sftp://user@host"`), and core only sees POSIX paths inside it. URIs are formed at the edges: drag-out, the clipboard, and foreign drop sources, which the adapter accepts as full URIs. The UI switches adapter and Explorer when the location bar names another mount, and mounts through `MountEnclosingVolume` with a `GtkMountOperation` on `G_IO_ERROR_NOT_MOUNTED`. GIO is usable without GTK, so this adapter is independent of the UI decision: it could even sit under the Fyne UI. One caveat: GIO refuses to trash on tmpfs ("system internal mounts") and reports `can-trash=false`, which core turns into the permanent-delete warning.

**Effort estimate for a full port.** The new `internal/ui` would replace about 1,600 lines of Fyne code. It covers the detail view with a column chooser and per-folder profiles, sorting, selection and DnD; breadcrumbs, navigation and status; operation dialogs (new, rename, delete confirmation); the preferences dialog; and a preview panel with a collapsible `GtkPaned`, preview pile tiles and Develop RAW. Converting `image.Image` to a `gdk.Texture` needs a small helper (`gdk.NewMemoryTexture`). Build, CI and packaging also need rework: a GOCACHE in CI, a GTK runtime dependency instead of the current self-contained binary, and the desktop file and icon. The GIO adapter could replace `localfs` or sit beside it. Estimate: 2–3 weeks of focused work, or about 8–10 tickets. The cold-build cost (more than 10 minutes) also stays with development.

**Provisional recommendation, pending MANUAL-CHECKS steps 3–12.** If the drag gestures (steps 4–7) and clipboard exchange with Dolphin or Nautilus (steps 8–9) pass, write ADR 0004 that replaces 0001 with GTK4 via gotk4 (pinned version). Every missing interaction in the ticket comes natively, and GIO/GVfs also answers ADR 0003's network-drive goal. Follow-up tickets:
- the ADR;
- the GIO `FileSystem` adapter, promoted from the prototype with tests;
- a gotk4 shell skeleton with navigation and status;
- the ColumnView detail view with core sorting and the column chooser;
- DnD, clipboard and trash;
- the preview panel and Paned;
- preferences and profiles;
- operation dialogs;
- CI caching and packaging with a GTK runtime dependency;
- removal of Fyne.

If DnD or clipboard interop fails, or GVfs listing is poor, keep Fyne and correct ADR 0001's cgo-free claim, which is wrong because Fyne (GL/GLFW) and go-libraw both use cgo. Adopting the GIO adapter on its own is still worth considering for network drives.

- 2026-12-14: User's manual results so far (KDE Plasma Wayland, GTK 4.18.6). Drag-out to Dolphin PASS, trash PASS, performance good. Ctrl-drag copy FAIL (it moved) and drop from Dolphin FAIL (never dropped, with `gtk_drop_target` criticals); both were prototype bugs, fixed by using one list-wide drop target and taking the action from the drop's offered actions. Awaiting retest. SFTP FAIL because GVfs (gvfs-backends) isn't installed on this KDE system, so GIO network access needs GVfs as a runtime dependency on KDE. Text tops look clipped (under investigation).
- 2026-12-14 retest after cdc9102: Ctrl-drag copy PASS, drag-out to Dolphin PASS, drop from Dolphin PASS (copies; four leftover `gtk_drop_target_async` criticals come from the location `gtk.Entry`'s built-in drop target, harmless). The user asked to grow the prototype into a full-featured GTK4 UI (tickets 21–27) and will decide on replacing the Fyne UI once it looks and feels better.
