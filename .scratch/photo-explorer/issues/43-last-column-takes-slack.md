# 43: The last column takes the extra width, not the first

**What to do:** Today the first column (Name) expands to fill spare width, so resizing other columns changes it. Make the last visible column expand instead, so the user-set Name width stays put.

**Blocked by:** 33

**Status:** done

- [x] Only the last visible column expands. This still holds after reordering, hiding or showing columns, and after switching profiles.
- [x] Saved widths are applied as fixed widths, and the expanding column's saved width works as its minimum.
- [x] A smoke check shows Name keeps its width when the window grows.

## Comments

Done. `syncColumns` now sets `expand` only on the last visible column, on every rebuild, so this holds after reorders, hide/show and profile switches. Name no longer expands. Saved widths stay as fixed widths, and GTK treats the fixed width of the expanding column as its minimum. The smoke run's `checkColumns` now checks the expand flags everywhere it runs. The new `smokeColumnSlack` cuts the profile down to Name and Type, widens the window by 200 px, and checks that Name keeps its width while Type takes the extra room. After that it restores the window size and the profile.
