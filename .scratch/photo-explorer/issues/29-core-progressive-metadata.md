# 29: Core — list first, load Photo metadata in the background

**What to build:** Today `ListFolder` reads every Photo's metadata before it returns, so a large Photo Folder shows nothing until all of it is read. Return the Entries straight from the FileSystem listing, then read metadata with a bounded worker pool and deliver results as they arrive (user stories 77 and 78). Found while reviewing ticket 23, whose "metadata arriving asynchronously updates rows in place" box depends on this.

**Blocked by:** none.

**Status:** ready-for-agent

**Where:** `internal/core` (keep it free of OS/UI code), then both UIs: `internal/ui` (Fyne) and `prototypes/gotk4`.

- [ ] Navigate/Back/Forward/Up/Refresh return Entries with file fields only; Photo Metadata Fields arrive afterwards through a core callback or channel, in batches, from a bounded number of workers.
- [ ] Folder classification (Photo/Regular) and the metadata failure status update when the results arrive; the profile-change notification fires at most once per listing.
- [ ] Navigating away cancels in-flight metadata work and no stale result reaches the UI (use the existing list generation).
- [ ] Sorting by a Metadata Field stays correct as values arrive (re-sort in place without losing selection).
- [ ] Both UIs update rows in place, keeping selection and scroll position; tick ticket 23's last box.
- [ ] Core tests cover ordering, cancellation and classification with a fake metadata reader.

## Comments
