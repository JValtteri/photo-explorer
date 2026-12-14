# 49: Child Folder sizes feed the totals (no double scan)

**What to fix (found reviewing ticket 46):** The current Folder's Folder Size scan and the new child-Folder scans each walk the same subtrees, so every byte is counted twice: for $HOME that's two 20-second walks. Selection totals still count Folders as 0 B, so selecting folders doesn't show their size. And symlinked child Folders show "0 B", which looks like a real size.

**Blocked by:** 46

**Status:** done

- [x] The current Folder's total is the sum of its files and its child Folder sizes, so each subtree is walked once. The grace-period rules and the `du -sx` choices from ticket 40 still hold, and "calculating…" or "—" for the total follow from its children's states.
- [x] Selection totals in the status bar include the calculated sizes of the selected Folders. While any is unknown the total says it is still calculating, e.g. "≥ 1.2 GiB, calculating…" or similar.
- [x] A symlinked child Folder shows a blank or "link" Size, not "0 B", and sorts with the unknown sizes.
- [x] Core tests cover the single walk (count List calls), selection totals with folders, and the symlink case. The status_test List-count checks go back to exact counts where they can.

## Comments

Done. The separate Folder Size scan is gone: each Folder's child size group now also gives its total (listed Files, symlinks left out, plus Ready child sizes), so every subtree is walked once and the root listing is reused. The total is "calculating…" while any child is, and "—" when the grace period cancels an unfinished group; unreadable and other-filesystem children read "—" and count 0, like du -sx. A finished group is kept past the grace period, as the ticket-40 total was (ticket 47 still owns the real cache). Selection totals use measured Folder sizes and read "N selected, ≥ X, calculating…" (or just "calculating…" while nothing is known). Linked child Folders get the new FolderSizeLink state: blank Size, sorted with the unknowns. List-count checks in status_test and childsizes_test are exact again; the smoke run also checks the status total.
