# 10: Status bar and Folder size

**What to build:** A bottom status bar that summarises the current selection or Folder, with non-blocking Folder size calculation that can be cancelled cleanly.

**Blocked by:** 02: Navigate Folders.

**Status:** ready-for-agent

- [ ] When Entries are selected, the status bar shows the number selected and their total size.
- [ ] When nothing is selected, the status bar shows the current Folder's Entry count and total size.
- [ ] Folder total size is calculated in the background without blocking browsing, showing "calculating…" until it finishes.
- [ ] Navigating away starts a five-second grace period; returning within it continues the scan, while returning after cancellation restarts the scan.
- [ ] A cancelled scan shows "—" rather than a stale or partial total.
- [ ] Selection summaries, grace-period cancellation and restart behaviour are tested at the core seam with a fake FileSystem.
