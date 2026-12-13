# 12: Locate the embedded RAW preview structurally

**What to build:** Find a RAW Photo's embedded JPEG using the file's own structure, instead of scanning all bytes for JPEG markers and fully decoding each candidate.

**Blocked by:** 11: Random-access reads through the FileSystem port.

**Status:** resolved

`preview.largestEmbeddedJPEG` searches the whole buffer for `FF D8 FF`, fully decodes up to 16 candidates and keeps the largest. That is slow, can pick a wrong JPEG, and needs the whole file in memory.

- [x] TIFF-based RAW Photos (CR2, NEF, ARW, DNG, ORF, PEF, RW2) locate previews from IFD0/SubIFD tags (`JPEGInterchangeFormat`/`Length`, `StripOffsets` with JPEG compression), choosing the largest by declared dimensions or length.
- [x] CR3 uses its preview boxes (`PRVW`, falling back to `THMB`); RAF uses the JPEG offset and length in its header.
- [x] Candidate dimensions are checked with `jpeg.DecodeConfig`; only the chosen preview is fully decoded.
- [x] The marker scan stays as a last-resort fallback for unknown layouts, bounded in bytes read.
- [x] Adapter tests with the fixture corpus prove the same or a larger preview is chosen as today, and that corrupt or unsupported Files still give a placeholder.

## Comments
- New `rawlayout.go`: one random-access walk per RAW Photo yields the preview candidates and the main Orientation (replacing the byte-slice `rawOrientation`). TIFF follows the IFD chain and SubIFDs (`JPEGInterchangeFormat`/`Length`, single-strip `StripOffsets`, RW2 `JpgFromRaw` 0x002E); CR3 reads `moov` (CMT1, THMB, first sample of each track, so track 1's full-size JPEG still wins as before) and the PRVW uuid box; RAF uses its header. Strips are not filtered by Compression: `jpeg.DecodeConfig` rejects raw/lossless data after a few bytes. Candidates are ranked by declared pixel area; only the winner is decoded. imagemeta was not used: it exposes no clean preview offsets. Unknown layouts fall back to a marker scan of the first 16 MiB (also DecodeConfig-ranked).
- portrait.CR2 (warm cache): ~1.2 s before and after (decoding the 5472x3648 JPEG dominates), bytes read 34,456,699 → 4,521,802. The saving matters for cold disks and network filesystems.
