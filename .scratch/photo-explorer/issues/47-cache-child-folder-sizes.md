# 47: Cache child Folder sizes for the session

**What to do:** Second slice of ticket 41. Keep the child Folder sizes from ticket 46 per path for the session, so going back to a Folder (after the grace period) does not rescan its child Folders right away.

**Blocked by:** 46, 49

**Status:** done

- [x] Finished child Folder sizes are cached per path for the session, so a Folder shown again uses them and does not rescan those child Folders.
- [x] A refresh of a Folder, or a file operation in it (or into one of its child Folders, such as a paste or a drop onto a Folder row), invalidates the affected cached sizes, so they are measured again.
- [x] Think about sharing the cache with the status-bar Folder Size scan (a child's size is that Folder's total once it is shown), and write down the choice.
- [x] Core tests cover cache hits and invalidation.

## Comments

Done. Finished child Folder sizes now live in a session cache by Path (`Explorer.folderSizes`, as counted in the parent, so "—" for unreadable or other-filesystem children), not in the per-Folder group, so they also survive a grace-period cancel; a Folder shown again only queues the children missing from the cache, and a token per measurement drops walks made stale by a change. Refresh (F5) forgets the cache under the current Folder and the cached sizes of its ancestors. File operations no longer go through Refresh: they forget the Paths that appeared, vanished or were replaced (and everything under them) and invalidate the changed Folders (paste/drop destination, move/delete sources' parents) plus their ancestors, so a paste onto a Folder row re-measures only that Folder. Sharing with the status-bar total (decided both ways): a Folder's cached size as a child is shown as its total while its own children are still being measured; and a child Folder whose own total is finished (it was shown) is not walked again, its total becomes its size in the parent (after the mount check). Grandchild sizes found during a walk are not cached, so entering a Folder still measures its children once. Core tests in `sizecache_test.go`.

