# 41: Show each folder's calculated size in the Size column

**What to do:** Today every folder shows 0 B in the Size column. Show each child folder's recursive size, calculated in the background, so it reads "calculating…" first and then the size.

**Blocked by:** 40

**Status:** split into 46, 47 and 48

- [ ] Core calculates child folder sizes in the background with bounded workers, reusing the Folder Size scanner. Results stream to the UI like progressive metadata, and the scans are cancelled when the user leaves the folder (same grace rules).
- [ ] The Size column shows "calculating…" while a folder's size is unknown, the size when it is done, and "—" if it was cancelled. Sorting by Size uses the calculated sizes, with unknown sizes last.
- [ ] Results are cached per path for the session, so going back to a folder doesn't rescan it right away. A refresh or a file operation in that folder invalidates the cache.
- [ ] The user can turn it off in Preferences (it is on by default), since it reads whole subtrees.
- [ ] Core tests and a smoke check cover it.

## Comments

- Split into three tickets: 46 (core streams child Folder sizes into the Size column, with grace cancellation and Size sorting), 47 (session cache and invalidation) and 48 (Preferences switch). The boxes here are ticked by those tickets.
