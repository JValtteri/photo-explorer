# 40: Folder Size of the home folder never finishes

**What the user saw:** "The folder size calculation times out too fast. My home folder didn't get calculated." Core has no timeout, only the 5-second grace after navigating away (spec stories 24–27), so find the real cause. Candidates: the scan aborts on the first unreadable entry or a symlink loop; the scan is cancelled by a refresh or metadata update, or by the per-Explorer context from ticket 31; or the UI shows "—" too early.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] Reproduce it on a large throwaway tree (and read-only on `$HOME` if needed). Write the cause here.
- [ ] A scan of a large folder runs to completion while the user stays in it. Unreadable subfolders are skipped (counted as partial if useful), symlinks are not followed, and other filesystems are counted or skipped according to a documented choice.
- [ ] Leaving the folder still cancels after the grace period, and returning within it still continues.
- [ ] Core tests cover the fixed cause.

## Comments
