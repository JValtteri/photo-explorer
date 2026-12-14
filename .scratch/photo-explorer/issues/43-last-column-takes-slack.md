# 43: The last column takes the extra width, not the first

**What to do:** Today the first column (Name) expands to fill spare width, so resizing other columns changes it. Make the last visible column expand instead, so the user-set Name width stays put.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] Only the last visible column expands. This still holds after reordering, hiding or showing columns, and after switching profiles.
- [ ] Saved widths are applied as fixed widths, and the expanding column's saved width works as its minimum.
- [ ] A smoke check shows Name keeps its width when the window grows.

## Comments
