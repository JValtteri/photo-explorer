# 44: Thumbnail (grid) view

**What to do:** Add a view toggle between the detail list and a thumbnail grid (GtkGridView sharing the same model and selection). Photos show a downscaled preview from the existing preview port, with embedded JPEG previews for RAW files; other entries show their icon. Thumbnails load lazily for visible items, with a bounded cache.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] A toolbar toggle and shortcuts (e.g. Ctrl+1 for details, Ctrl+2 for thumbnails) switch views. The choice is saved, at least per session or in preferences.
- [ ] Selection, sorting, context menu, drag and drop, double-click open and keyboard navigation work in the grid as in the list.
- [ ] Thumbnails load off the UI thread and only for visible items. Loads are cancelled on navigation, and memory is bounded.
- [ ] A thumbnail size option (slider or a few presets) is nice to have. Split it into its own ticket if it grows.
- [ ] A smoke check covers switching and loading a thumbnail.

If this turns out to be several tasks, split it into tickets before starting.

## Comments
