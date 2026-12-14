# 39: Esc clears the selection

**What to do:** Pressing Esc in the file list deselects everything, so the status bar and preview panel show the current folder's stats again instead of the selection's.

**Blocked by:** 33

**Status:** done

- [x] Esc in the list (and in the tree, if focus is there) clears the selection. In the location entry, Esc keeps its current behaviour (cancelling the edit).
- [x] After Esc, the status bar shows the folder totals and any message about a selected file is gone.
- [x] A smoke check covers it.

## Comments

Done. Esc is a window-wide key (`onKey` → `escapeSelection` in shell.go) that acts only when the focus is in the list or the tree: it unselects all rows, so core's summary goes back to the Folder totals, and clears a file message. The location field keeps its own Esc (cancel edit). `smokeEscape` (smoke_status.go) checks the list, the tree and the location field.
