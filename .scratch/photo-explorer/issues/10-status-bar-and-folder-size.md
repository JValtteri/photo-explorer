# 10: Status bar and Folder size

**What to build:** A bottom status bar that summarises the current selection or Folder, with non-blocking Folder size calculation that can be cancelled cleanly.

**Blocked by:** 02: Navigate Folders.

**Status:** resolved

- [x] When Entries are selected, the status bar shows the number selected and their total size.
- [x] When nothing is selected, the status bar shows the current Folder's Entry count and total size.
- [x] Folder total size is calculated in the background without blocking browsing, showing "calculating…" until it finishes.
- [x] Navigating away starts a five-second grace period; returning within it continues the scan, while returning after cancellation restarts the scan.
- [x] A cancelled scan shows "—" rather than a stale or partial total.
- [x] Selection summaries, grace-period cancellation and restart behaviour are tested at the core seam with a fake FileSystem.

## Comments

Implemented `core.Explorer` status/selection API (`SetSelection`, `Selection`, `StatusSummary`, `StatusFor`, `OnStatusChanged`), an asynchronous cancellable Folder size scan with injectable `Clock`/`WithFolderSizeGrace` timing hooks, and a bottom Fyne status bar wired to core status changes. `Explorer.Status()` remains the non-modal metadata message from ticket 05. Size scans read only through `core.FileSystem`. Core tests cover selection and Folder summaries, non-blocking navigation, five-second grace continuation, cancellation with "—", restart, and status strings; `go test`, `go test -race`, both builds, `go vet` and a headless smoke check pass.
