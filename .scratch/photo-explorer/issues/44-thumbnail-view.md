# 44: Grid view toggle (icons)

**What to do:** First slice of the thumbnail view. Add a view toggle between the detail list and a grid (GtkGridView sharing the same model and selection). In this slice every tile shows the Entry's icon and Name; real thumbnails are ticket 50.

**Blocked by:** 33

**Status:** done

Split into: 44 (this, the grid and the toggle), 50 (lazy thumbnails), 51 (context menu and drag and drop in the grid), 52 (sorting from the grid), 53 (thumbnail size, view saved in preferences).

- [x] A toolbar toggle and shortcuts (Ctrl+1 for details, Ctrl+2 for the grid) switch views. The choice holds for the session (navigating keeps it).
- [x] The grid shares the list's model and selection: switching keeps the selection, and the grid shows core's sort order.
- [x] Double-click and Enter open, as in the list. Keyboard navigation (arrows, type-ahead, Tab between panes, Escape, Backspace) works in the grid.
- [x] A smoke check covers switching both ways with the selection kept.

## Comments

- Done. `internal/gtkui/grid.go`: a GtkStack holds the ColumnView and a GtkGridView on the same MultiSelection; the grid gets the model only while shown, so a hidden grid binds no tiles. Linked toolbar toggles and Ctrl+1/Ctrl+2 switch; the choice is an app field, so it holds across navigation and location switches for the session. Focus follows when it was in the list, and the first selected Entry is scrolled into view. Type-ahead, Tab panes, Escape, activation, focus returns after operations, and the Rename/New popovers now use the shown view. The context menu, drag and drop and header sorting are still list-only (tickets 51, 52). Smoke: `smokeGrid` (`smoke_grid.go`).
