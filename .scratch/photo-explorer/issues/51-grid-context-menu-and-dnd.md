# 51: Context menu and drag and drop in the grid view

**What to do:** Split from ticket 44. The list's context menu (ops.go) and drag and drop (dnd.go) are tied to the ColumnView's cells. Make them work in the grid as in the list.

**Blocked by:** 44

**Status:** ready-for-agent

- [ ] Right-click on a tile opens the same context menu as on a row (selecting the tile first if it was not selected); right-click on empty grid space opens the Folder menu. (The F2/New popovers already point at the tile or the grid since ticket 44.)
- [ ] Tiles are drag sources; dropping on a Folder tile moves/copies into it (with the drop highlight), dropping on empty space targets the current Folder, as in the list.
- [ ] A smoke check opens the context menu in the grid and runs one drop-target hit test.

## Comments
