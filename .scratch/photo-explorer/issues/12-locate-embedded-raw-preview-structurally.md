# 12: Locate the embedded RAW preview structurally

**What to build:** Find a RAW Photo's embedded JPEG using the file's own structure, instead of scanning all bytes for JPEG markers and fully decoding each candidate.

**Blocked by:** 11: Random-access reads through the FileSystem port.

**Status:** ready-for-agent

`preview.largestEmbeddedJPEG` searches the whole buffer for `FF D8 FF`, fully decodes up to 16 candidates and keeps the largest. That is slow, can pick a wrong JPEG, and needs the whole file in memory.

- [ ] TIFF-based RAW Photos (CR2, NEF, ARW, DNG, ORF, PEF, RW2) locate previews from IFD0/SubIFD tags (`JPEGInterchangeFormat`/`Length`, `StripOffsets` with JPEG compression), choosing the largest by declared dimensions or length.
- [ ] CR3 uses its preview boxes (`PRVW`, falling back to `THMB`); RAF uses the JPEG offset and length in its header.
- [ ] Candidate dimensions are checked with `jpeg.DecodeConfig`; only the chosen preview is fully decoded.
- [ ] The marker scan stays as a last-resort fallback for unknown layouts, bounded in bytes read.
- [ ] Adapter tests with the fixture corpus prove the same or a larger preview is chosen as today, and that corrupt or unsupported Files still give a placeholder.
