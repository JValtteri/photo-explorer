# 46: Child Folder sizes stream into the Size column

**What to do:** First slice of ticket 41. Today every Folder shows 0 B in the Size column. Measure each child Folder of the shown Folder in the background, reusing the Folder Size scanner, and stream the results to the UI like progressive metadata. The Size column reads "calculating…" first, then the size.

**Blocked by:** 40

**Status:** done

- [x] Core measures the child Folders of the shown Folder in the background with a bounded number of workers, reusing the Folder Size scanner (`folderSize`). Results stream to listeners in batches, like progressive metadata, and only while that Folder is shown.
- [x] Leaving the Folder cancels its child scans after the same grace period as the Folder Size scan. Returning within it continues them (finished sizes are kept). Returning after it starts again (no cache yet: ticket 47).
- [x] The Size column shows "calculating…" while a child Folder's size is unknown, the size when it is done, and "—" if its scan failed or was cancelled. Sorting by Size uses the calculated sizes, with unknown sizes last in both directions.
- [x] Core tests cover streaming, the bounded worker count, grace-period cancellation and return, and sorting. A smoke check sees a child Folder's size in the Size column.

## Comments

- Done. `internal/core/childsizes.go`: each shown Folder gets a child-size group (two workers, `folderSize` per child, batched `FolderSizesUpdate`s through `OnFolderSizesChanged`, published only while that Folder is current). The group lives on for the grace period after the user leaves: returning in time keeps finished sizes and continues the rest; after it the group is dropped and the sizes are measured again. `Metadata.FolderSize` carries the state: the Size Field has no value until Ready (so Size sorts put unknown sizes last) and reads "calculating…" or "—". `Entry.Size` stays the listed size, so selection totals are unchanged. Symlinked child Folders are not measured (they keep "0 B"); child Folders on another filesystem show "—". GTK: `status.go` subscribes and reuses `applyMetadata`. Tests in `childsizes_test.go`; three status tests now allow the extra List of a child Folder. Smoke: `smokeChildSizes` (`smoke_foldersize.go`). Cache and the Preferences switch are tickets 47 and 48.
