# 04: Drag and drop

**What to build:** Pointer-driven moving and copying of Entries inside the app, plus importing files dropped from outside the app.

**Blocked by:** 03: Organise Entries.

**Status:** resolved

- [x] Dragging an Entry onto a Folder inside the app moves it into that Folder.
- [x] Holding Ctrl while dragging copies the Entry instead of moving it.
- [x] Dropping files from the desktop or another file manager into a Folder inside the app copies them in.
- [x] Dragging Entries out of the app to other applications is not implemented.
- [x] Drag-and-drop intent is translated into the same operation commands as the context menu and is tested at the core seam with a fake FileSystem; the Fyne interaction is smoke-tested manually.

## Comments

Implemented `core.DropIntent` and `Explorer.Drop`, which translate a completed drag into the same `Copy`/`Move` commands used by the context menu; `External` forces copy and a missing in-app destination returns `ErrDragOutUnsupported`. Core tests with the fake FileSystem cover internal move, Ctrl-drag copy, external import and rejection of drag-out. In Fyne, detail-list and tree Folder labels act as drop targets through hover/mouse-up tracking; `Window.SetOnDropped` imports `file:` URIs into the hovered Folder, falling back to the current Folder. Fyne's `DragEvent` has no modifier flags, so Ctrl is captured at mouse-down (press Ctrl before starting the drag). Fyne provides no cross-application drag payload, so Entries cannot be dragged out; non-file URIs are skipped. Manual headless smoke and a temporary in-package glue check passed; no widget tests were committed per the spec.
