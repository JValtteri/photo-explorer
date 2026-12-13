# 13: Downscale previews before caching

**What to build:** Store preview images in the in-memory cache at display size, not at the size of the full embedded JPEG or decoded image.

**Blocked by:** None. Pairs well with 12.

**Status:** ready-for-agent

The thumbnail cache currently holds the embedded JPEG bytes as-is (often 6000 px wide) or a full-size re-encode of PNG/WebP/GIF Photos, so a modest number of entries can use hundreds of MB.

- [ ] Previews are downscaled (for example with `golang.org/x/image/draw`, CatmullRom or ApproxBiLinear) to a configurable maximum long edge before caching. A sensible default covers a large preview panel on a HiDPI screen (around 2048 px).
- [ ] Images already smaller than the limit are not upscaled or needlessly re-encoded.
- [ ] Pile preview images use the same or a smaller limit.
- [ ] Developed RAW previews (ticket 08) follow the same rule.
- [ ] The cache limits memory, not only the number of entries, or the docs state why the entry count is enough after downscaling.
- [ ] Adapter tests check the size of the output image; existing cache-key behaviour (path, size, modification time) is unchanged.
