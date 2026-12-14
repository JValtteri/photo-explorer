# 29: Core — list first, load Photo metadata in the background

**What to build:** Today `ListFolder` reads every Photo's metadata before it returns, so a large Photo Folder shows nothing until all of it is read. Return the Entries straight from the FileSystem listing, then read metadata with a bounded worker pool and deliver results as they arrive (user stories 77 and 78). Found while reviewing ticket 23, whose "metadata arriving asynchronously updates rows in place" box depends on this.

**Blocked by:** none.

**Status:** done

**Where:** `internal/core` (keep it free of OS/UI code), then both UIs: `internal/ui` (Fyne) and `prototypes/gotk4`.

- [x] Navigate/Back/Forward/Up/Refresh return Entries with file fields only; Photo Metadata Fields arrive afterwards through a core callback or channel, in batches, from a bounded number of workers.
- [x] Folder classification (Photo/Regular) and the metadata failure status update when the results arrive; the profile-change notification fires at most once per listing.
- [x] Navigating away cancels in-flight metadata work and no stale result reaches the UI (use the existing list generation).
- [x] Sorting by a Metadata Field stays correct as values arrive (re-sort in place without losing selection).
- [x] Both UIs update rows in place, keeping selection and scroll position; tick ticket 23's last box.
- [x] Core tests cover ordering, cancellation and classification with a fake metadata reader.

## Comments

**Agent (2026-12-14):** Done in core, the Fyne UI and the GTK4 prototype.

- Core: `runList` lists through the FileSystem port, applies metadata already in the `MetadataLoader` cache, and returns. The remaining Photos are read by `MetadataLoader.Stream` (bounded by a loader-wide slot pool, so a cancelled listing and its replacement together never exceed the worker count) and merged in batches (`internal/core/progressive.go`). Listeners registered with `Explorer.OnMetadataChanged(func(MetadataUpdate))` get the whole re-sorted listing, the changed Paths, the failure status, `ProfileChanged` (set on at most one update per listing, when the Folder becomes a Photo Folder) and `Done`. Navigation cancels the previous listing's context; a publish lock ordered against the start of `runList` keeps any update of a superseded listing from being delivered. `WaitForMetadata(ctx)` waits until the current and all superseded listings' workers have stopped (tests, smoke runs, the headless binary). The selection is kept by Path and refreshed with the new values. `ListFolder` still waits for all metadata (one-shot callers and adapter tests).
- Fyne (`internal/ui/metadata.go`): updates hop to the Fyne thread; `applyMetadata` replaces the rows when the shown listing has the same Paths, remaps the multi-selection, anchor and focused row by Path (moving the table's own selected cell without firing its callbacks, so it only scrolls if the focused row moved), switches columns when the profile changed, updates the status label and re-focuses the preview when a selected Entry changed. `applyEntries` prefers core's fresher Entries for the same listing, so updates that land between a command returning and the UI applying it are not lost.
- GTK4 prototype: `status.go` subscribes next to the status listener; `detail.go` splits `show` into `showRows` (in-place rebind or splice with selection/scroll kept) and adds `applyMetadata`. Unbound cells and cells left behind by a removed column now forget their Path, which the in-place rebind otherwise blanked (smoke caught it). Smoke steps wait for metadata to settle and check that every row matches core's metadata; manual check 35 added.
- Tests: `internal/core/progressive_metadata_test.go` (file fields first, batches from bounded workers, single profile change, failure status, cancellation with no stale update and no queued reads, sort by ISO as values arrive with selection kept, cached revisit) and `internal/ui/metadata_test.go` (rows re-sort in place, selection follows by Path, columns switch). Existing core tests that inspect metadata after `Open` now call `WaitForMetadata`.
- Verified: root `go build`, `go vet`, `go test ./...`, `go test -race ./internal/core/...`, `go test -tags ci ./...`; prototype build, `go test ./...` and `-smoke` (SMOKE PASS) on `test-data/` and on a Regular Folder with a Photo subfolder.

**Agent (2026-12-14), race fix:** `go test -race ./internal/ui/` flagged `TestShellUpdatesRowsInPlaceAsMetadataArrives`. The app was fine: `previewResult` hands every core render to `fyne.Do`, which the real driver queues on the Fyne thread. Fyne's test driver instead runs `fyne.Do` inline on the calling goroutine, and the test's `previewGate` called `apply()` right there, so `updatePreview` ran on core's preview goroutine while the test goroutine was still inside `table.Select` (refreshNavigation). The gate now only queues each result; the test goroutine, standing in for the Fyne thread, applies it while waiting for the settled preview. No production code changed. The metadata path needs no change in the test: its listeners finish before `WaitForMetadata` returns, and the test goroutine touches nothing UI-side meanwhile.
