# 44: Grid view toggle (icons)

**What to do:** First slice of the thumbnail view. Add a view toggle between the detail list and a grid (GtkGridView sharing the same model and selection). In this slice every tile shows the Entry's icon and Name; real thumbnails are ticket 50.

**Blocked by:** 33

**Status:** ready-for-agent

Split into: 44 (this, the grid and the toggle), 50 (lazy thumbnails), 51 (context menu and drag and drop in the grid), 52 (sorting from the grid), 53 (thumbnail size, view saved in preferences).

- [ ] A toolbar toggle and shortcuts (Ctrl+1 for details, Ctrl+2 for the grid) switch views. The choice holds for the session (navigating keeps it).
- [ ] The grid shares the list's model and selection: switching keeps the selection, and the grid shows core's sort order.
- [ ] Double-click and Enter open, as in the list. Keyboard navigation (arrows, type-ahead, Tab between panes, Escape, Backspace) works in the grid.
- [ ] A smoke check covers switching both ways with the selection kept.

## Comments
