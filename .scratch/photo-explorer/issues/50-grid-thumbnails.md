# 50: Thumbnails in the grid view

**What to do:** Split from ticket 44. Photos in the grid show a downscaled preview from the existing preview port (embedded JPEG previews for RAW files); other Entries keep their icon.

**Blocked by:** 44

**Status:** done

- [x] Photo tiles show a thumbnail from the preview port, downscaled to the tile size and correctly oriented. Until it arrives (or if it fails) the tile shows the icon.
- [x] Thumbnails load off the UI thread with a bounded number of workers, and only for bound (visible) tiles. Leaving the Folder or switching back to the list cancels pending loads.
- [x] Decoded thumbnails live in a bounded cache (count or bytes), so memory stays bounded in large Folders.
- [x] A smoke check opens the grid on a Folder with photos and sees a thumbnail loaded.

## Comments

- Done. `internal/gtkui/thumbs.go`: a bound Photo tile asks for its thumbnail; a FIFO queue (3 workers, one load per path) renders it through a second preview adapter with `WithMaxEdge(192)` (2x the 96 px tile, so embedded RAW JPEGs come back downscaled and oriented) and decodes the texture off the main loop. Unbinding a tile drops or cancels its load; leaving the Folder, switching location, or switching to the list cancels all and bumps a generation so late results are dropped. Textures sit in an LRU bounded at 1024 entries / 48 MiB (failures cached as "no thumbnail", so the icon stays). Unit tests: `thumbs_test.go`; smoke: `smokeGridThumbs` (`smoke_grid.go`).
