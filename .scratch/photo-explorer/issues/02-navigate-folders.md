# 02: Navigate Folders

**What to build:** Folder navigation that lets the user move around the local filesystem and see the detail list update for the current Folder.

**Blocked by:** 01: Launchable explorer shell with core ports.

**Status:** resolved

- [x] A breadcrumb bar shows the current Folder path and each segment can be clicked to navigate to it.
- [x] Back, Forward and Up buttons navigate history and parent Folders, and are disabled when there is nowhere to go.
- [x] A collapsible folder tree on the left lets the user select a Folder and updates the detail list.
- [x] Navigating away cancels any in-flight listing work for the previous Folder.
- [x] Navigation behaviour, including cancellation, is tested at the core seam with a fake FileSystem.

## Comments

- Landed `core.Explorer` navigation state with `Open`, `Navigate`, `Back`, `Forward`, `Up`, `Breadcrumbs`, `ChildFolders`, `CanBack/CanForward/CanUp`, plus `core.Breadcrumb` and `core.FolderNode`. Each listing runs under its own cancellable context; a new navigation cancels the previous one and a stale result is discarded even if the adapter ignores cancellation.
- Rebuilt the Fyne shell with clickable breadcrumb segments, history buttons with correct disabled states, and a lazily loaded, collapsible folder tree in an `HSplit`. All browsing still goes through `core.FileSystem`; core and UI contain no direct OS filesystem calls.
- Added fake-FileSystem core tests for breadcrumbs, Back/Forward/Up history, folder-tree selection, cancellation of a blocked listing, and discarding stale listings. `go test -race ./...`, `go build ./...`, `go build -tags ci ./...`, `go vet ./...` and the headless smoke run pass; breadcrumb/tree/button gestures were checked manually with Fyne's headless driver.
- Followed the environment notes for headless work: `-tags ci` compiles without GL/X11 headers. The XDG configuration adapter from ticket 01 was left unchanged.
- Caveat: superseded listings currently surface `context.Canceled`; there is no distinct exported sentinel. Widget-level tests remain out of scope per the spec.
