# 40: Folder Size of the home folder never finishes

**What the user saw:** "The folder size calculation times out too fast. My home folder didn't get calculated." Core has no timeout, only the 5-second grace after navigating away (spec stories 24–27), so find the real cause. Candidates: the scan aborts on the first unreadable entry or a symlink loop; the scan is cancelled by a refresh or metadata update, or by the per-Explorer context from ticket 31; or the UI shows "—" too early.

**Blocked by:** 33

**Status:** done

- [x] Reproduce it on a large throwaway tree (and read-only on `$HOME` if needed). Write the cause here.
- [x] A scan of a large folder runs to completion while the user stays in it. Unreadable subfolders are skipped (counted as partial if useful), symlinks are not followed, and other filesystems are counted or skipped according to a documented choice.
- [x] Leaving the folder still cancels after the grace period, and returning within it still continues.
- [x] Core tests cover the fixed cause.

## Cause

Not a timeout. `folderSize` returned on the first `List` error, and the GIO adapter types a link to a Folder as a Folder (it follows links), so the scan walked into symlinks. In `$HOME` it followed Steam runtime links to `/etc/ssl/private` (root-only): "Permission denied" ended the whole scan after about 9 s, and the status bar showed "—". Wine prefixes also link `dosdevices/z:` to `/`, which would have re-entered the whole filesystem (paths through the link never repeat, so the visited set could not stop it).

Fix (behaves like `du -sx`): an unreadable child Folder is skipped and the rest is counted (only a failure to list the measured Folder itself, or cancellation, ends the scan); symlinks are never followed (`FileInfo.IsSymlink`); Folders on another filesystem than the measured Folder are skipped (`FileInfo.Filesystem`, from `id::filesystem` in GIO and `st_dev` in localfs), so mounted network shares and pseudo-filesystems are not walked. Partial totals are not marked in the UI. The grace-period logic is unchanged.

## Comments

- Done. Reproduced on `$HOME` read-only through the GIO adapter: "83 Entries, —" after 8.8 s, from `.../usr/lib/ssl/private: Permission denied` reached through a Steam symlink. After the fix: "83 Entries, 99.1 GiB" in 22 s (`du -sx --apparent-size` says 96G; the gap is hard links counted twice). Core tests in `internal/core/foldersize_test.go`, plus a GIO test with a link to `/` and a chmod-0 Folder. Existing grace tests still pass; go test, go vet and -smoke pass.
