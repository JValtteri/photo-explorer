# 53: Thumbnail size option, view saved in preferences

**What to do:** Split from ticket 44 (nice-to-have). Let the user choose the thumbnail size, and remember the view and size across restarts.

**Blocked by:** 50

**Status:** ready-for-agent

- [ ] A slider or a few size presets (e.g. Small/Medium/Large) change the tile and thumbnail size; Ctrl+scroll or Ctrl+plus/minus in the grid is a plus.
- [ ] The chosen view (list or grid) and the thumbnail size are saved in preferences and restored at start.
- [ ] Changing the size reloads visible thumbnails at the new size without leaking the old ones (the cache stays bounded).

## Comments
