# 03: Organise Entries

**What to build:** Everyday file management for Entries through a right-click context menu and keyboard shortcuts, using the XDG trash with an explicit permanent-delete warning when trash is unavailable.

**Blocked by:** 02: Navigate Folders.

**Status:** resolved

- [x] The user can create a Folder and create an empty File in the current Folder.
- [x] The user can rename, copy and move selected Entries.
- [x] The user can delete Entries to the XDG trash; no other permanent delete action exists.
- [x] If XDG trash is unavailable, a warning states the deletion is permanent and the user can cancel before it proceeds.
- [x] Every operation is available from the context menu and from a keyboard shortcut, and the detail list reflects the result.
- [x] Operation commands and the trash-unavailable path are tested at the core seam with a fake FileSystem.

## Comments

- 2026-11-26: Added `Explorer.CreateFolder/CreateFile/Rename/Copy/Move/Delete/Refresh` over an extended `FileSystem` port (`Mkdir`, `Create`, `Rename`, `Copy`, `Move`, `TrashAvailable`, `Trash`, `Delete`). Core refuses permanent deletion unless `DeleteConfirmation` accepts the warning (`ErrDeleteCancelled` on cancel); localfs implements XDG home trash with `.trashinfo` written before the move. The Fyne shell exposes all operations in a right-click menu and via Ctrl+Shift+N/F, F2, Ctrl+C/X/V and Delete; routine work uses an inline name editor and an in-app copy/move clipboard, with a modal dialog only for the permanent-delete warning. Core tests use an in-memory fake FileSystem; adapter tests cover real operations and trash layout. Verified with `go test ./...`, `go test -race ./...`, `go build ./...`, `go build -tags ci ./...`, `go vet ./...` and headless UI smoke checks. Merged the latest integration tip (tickets 05, 07 and 10) and reconciled selection with core status reporting, the preview panel and folder-size refresh after operations.
