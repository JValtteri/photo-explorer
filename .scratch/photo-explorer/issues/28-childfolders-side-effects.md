# 28: ChildFolders must not read metadata or reclassify the Folder

**What to fix:** `Explorer.ChildFolders` (`internal/core/navigation.go`) goes through `ListFolder`, so expanding a tree node reads Photo metadata for every file in that child folder, may set a status message, and overwrites the current Folder's Photo Folder / Regular Folder classification. Both the Fyne tree (`internal/ui/shell.go`) and the GTK4 prototype tree (ticket 22) call it. Found while reviewing ticket 22.

**Blocked by:** none.

**Status:** resolved

- [x] `ChildFolders` lists through the FileSystem port only: no metadata reads, no status change, no classification change. Order stays the same (case-insensitive name, then name).
- [x] A core test shows that calling `ChildFolders` on another folder leaves the current Folder's profile and status untouched and calls the metadata reader zero times.
- [x] Remove the workaround note from ticket 22 if it no longer applies.

## Comments

- Agent: `ChildFolders` now calls `FileSystem.List` directly and keeps only folders, sorted as before; `ListFolder` is no longer involved. New test `TestExplorerChildFoldersHasNoMetadataStatusOrProfileSideEffects` (`internal/core/navigation_test.go`) checks zero metadata reads and unchanged status, profile and `IsPhotoFolder`. Removed the workaround follow-up from ticket 22.
