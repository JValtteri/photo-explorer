# 13: Downscale previews before caching

**What to build:** Store preview images in the in-memory cache at display size, not at the size of the full embedded JPEG or decoded image.

**Blocked by:** None. Pairs well with 12.

**Status:** resolved

The thumbnail cache currently holds the embedded JPEG bytes as-is (often 6000 px wide) or a full-size re-encode of PNG/WebP/GIF Photos, so a modest number of entries can use hundreds of MB.

- [x] Previews are downscaled (for example with `golang.org/x/image/draw`, CatmullRom or ApproxBiLinear) to a configurable maximum long edge before caching. A sensible default covers a large preview panel on a HiDPI screen (around 2048 px).
- [x] Images already smaller than the limit are not upscaled or needlessly re-encoded.
- [x] Pile preview images use the same or a smaller limit.
- [x] Developed RAW previews (ticket 08) follow the same rule.
- [x] The cache limits memory, not only the number of entries, or the docs state why the entry count is enough after downscaling.
- [x] Adapter tests check the size of the output image; existing cache-key behaviour (path, size, modification time) is unchanged.

## Comments

- Resolved: `preview.DefaultMaxEdge` = 2048 (`WithMaxEdge` to override). Each Photo is decoded once, downscaled (2:1 box halving via ApproxBiLinear, then BiLinear) before EXIF rotation, and encoded once; an upright JPEG within the limit keeps its original bytes. Pile tiles use the same Previewer, so the same limit. The LibRaw developer downscales before encoding (`raw.WithMaxEdge`), and the adapter also limits any oversized developed JPEG. Cache is now bounded by 64 entries and 64 MiB (`WithCacheBytes`). Real 5472x3648 CR2 preview now renders in ~1.2 s, of which ~0.5 s is the full-size JPEG decode.
