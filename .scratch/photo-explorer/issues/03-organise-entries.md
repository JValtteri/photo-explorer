# 03: Organise Entries

**What to build:** Everyday file management for Entries through a right-click context menu and keyboard shortcuts, using the XDG trash with an explicit permanent-delete warning when trash is unavailable.

**Blocked by:** 02: Navigate Folders.

**Status:** ready-for-agent

- [ ] The user can create a Folder and create an empty File in the current Folder.
- [ ] The user can rename, copy and move selected Entries.
- [ ] The user can delete Entries to the XDG trash; no other permanent delete action exists.
- [ ] If XDG trash is unavailable, a warning states the deletion is permanent and the user can cancel before it proceeds.
- [ ] Every operation is available from the context menu and from a keyboard shortcut, and the detail list reflects the result.
- [ ] Operation commands and the trash-unavailable path are tested at the core seam with a fake FileSystem.
