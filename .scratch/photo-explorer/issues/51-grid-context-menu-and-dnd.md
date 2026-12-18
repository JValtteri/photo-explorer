# 51: Context menu and drag and drop in the grid view

**What to do:** Split from ticket 44. The list's context menu (ops.go) and drag and drop (dnd.go) are tied to the ColumnView's cells. Make them work in the grid as in the list.

**Blocked by:** 44

**Status:** done

- [x] Right-click on a tile opens the same context menu as on a row (selecting the tile first if it was not selected); right-click on empty grid space opens the Folder menu. (The F2/New popovers already point at the tile or the grid since ticket 44.)
- [x] Tiles are drag sources; dropping on a Folder tile moves/copies into it (with the drop highlight), dropping on empty space targets the current Folder, as in the list.
- [x] A smoke check opens the context menu in the grid and runs one drop-target hit test.

## Comments

- Done. The grid reuses the list's menu, actions and drop plumbing through three hit-test maps keyed by `widgetID`: `a.tileRoots map[uintptr]*tile` (grid.go) is the grid counterpart of detail.go's `a.roots` and tree.go's `a.treeRowRoots`. `gridEntryAt` (ops.go) resolves a point to the tile's Entry for the context menu and the row actions, and `folderGridAt` (dnd.go) to the Folder path for the drop target, so right-click on a tile opens the same menu as on a row (selecting the tile first when it was not selected), right-click on empty grid space opens the Folder menu, tiles drag as sources, and a drop on a Folder tile moves/copies into it with the highlight while a drop on empty space targets the current Folder, as in the list. `openContextMenu` (ops.go) now guards its re-parenting (only `Unparent` + `SetParent` when the parent differs, as `closeChooser` in columns.go does), which removes the `set_parent` assertion errors the menu raised over grid tiles. Smoke: `smokeGridMenu` (smoke_grid.go) opens the context menu on a tile (checking it selects the tile alone) and runs one drop-target hit test over the visible Folder tiles. Verified: `go vet`, the `ci` build, and repeated `-smoke` runs, SMOKE PASS each time.
- The pre-existing "stale metadata" smoke flake (child Folder sizes arriving after the settle gate) is fixed in ticket 54; the smoke run's default start Folder moved to the project checkout for the same reason (ticket 54).
