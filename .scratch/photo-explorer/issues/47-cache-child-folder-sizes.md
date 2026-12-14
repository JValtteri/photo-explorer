# 47: Cache child Folder sizes for the session

**What to do:** Second slice of ticket 41. Keep the child Folder sizes from ticket 46 per path for the session, so going back to a Folder (after the grace period) does not rescan its child Folders right away.

**Blocked by:** 46, 49

**Status:** ready-for-agent

- [ ] Finished child Folder sizes are cached per path for the session, so a Folder shown again uses them and does not rescan those child Folders.
- [ ] A refresh of a Folder, or a file operation in it (or into one of its child Folders, such as a paste or a drop onto a Folder row), invalidates the affected cached sizes, so they are measured again.
- [ ] Think about sharing the cache with the status-bar Folder Size scan (a child's size is that Folder's total once it is shown), and write down the choice.
- [ ] Core tests cover cache hits and invalidation.

## Comments
