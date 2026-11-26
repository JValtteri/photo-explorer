# 04: Drag and drop

**What to build:** Pointer-driven moving and copying of Entries inside the app, plus importing files dropped from outside the app.

**Blocked by:** 03: Organise Entries.

**Status:** ready-for-agent

- [ ] Dragging an Entry onto a Folder inside the app moves it into that Folder.
- [ ] Holding Ctrl while dragging copies the Entry instead of moving it.
- [ ] Dropping files from the desktop or another file manager into a Folder inside the app copies them in.
- [ ] Dragging Entries out of the app to other applications is not implemented.
- [ ] Drag-and-drop intent is translated into the same operation commands as the context menu and is tested at the core seam with a fake FileSystem; the Fyne interaction is smoke-tested manually.
