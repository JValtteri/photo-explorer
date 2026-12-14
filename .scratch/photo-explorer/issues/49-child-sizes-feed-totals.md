# 49: Child Folder sizes feed the totals (no double scan)

**What to fix (found reviewing ticket 46):** The current Folder's Folder Size scan and the new child-Folder scans each walk the same subtrees, so every byte is counted twice: for $HOME that's two 20-second walks. Selection totals still count Folders as 0 B, so selecting folders doesn't show their size. And symlinked child Folders show "0 B", which looks like a real size.

**Blocked by:** 46

**Status:** ready-for-agent

- [ ] The current Folder's total is the sum of its files and its child Folder sizes, so each subtree is walked once. The grace-period rules and the `du -sx` choices from ticket 40 still hold, and "calculating…" or "—" for the total follow from its children's states.
- [ ] Selection totals in the status bar include the calculated sizes of the selected Folders. While any is unknown the total says it is still calculating, e.g. "≥ 1.2 GiB, calculating…" or similar.
- [ ] A symlinked child Folder shows a blank or "link" Size, not "0 B", and sorts with the unknown sizes.
- [ ] Core tests cover the single walk (count List calls), selection totals with folders, and the symlink case. The status_test List-count checks go back to exact counts where they can.

## Comments
