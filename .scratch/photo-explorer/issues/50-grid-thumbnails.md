# 50: Thumbnails in the grid view

**What to do:** Split from ticket 44. Photos in the grid show a downscaled preview from the existing preview port (embedded JPEG previews for RAW files); other Entries keep their icon.

**Blocked by:** 44

**Status:** ready-for-agent

- [ ] Photo tiles show a thumbnail from the preview port, downscaled to the tile size and correctly oriented. Until it arrives (or if it fails) the tile shows the icon.
- [ ] Thumbnails load off the UI thread with a bounded number of workers, and only for bound (visible) tiles. Leaving the Folder or switching back to the list cancels pending loads.
- [ ] Decoded thumbnails live in a bounded cache (count or bytes), so memory stays bounded in large Folders.
- [ ] A smoke check opens the grid on a Folder with photos and sees a thumbnail loaded.

## Comments
