# 15: Evaluate imagemeta in place of the hand-written EXIF parser

**What to build:** A decision on whether a maintained pure-Go metadata library should replace `internal/adapters/metadata/tiff.go`, and possibly the LibRaw metadata fallback.

**Type:** research

**Blocked by:** None. If adopted, do it before or together with 11.

**Status:** ready-for-agent

The metadata adapter has a hand-written TIFF/EXIF/ISOBMFF parser (about 400 lines), with LibRaw as a cgo fallback. `github.com/evanoberholster/imagemeta` claims pure-Go support for CR2, CR3, NEF, ARW, DNG, RAF, RW2, ORF, PEF, JPEG and more.

- [ ] Check the library's maintenance state, licence and API, and whether it works with an `io.ReaderAt` from the FileSystem port.
- [ ] Run it against the checked-in fixture corpus and compare every Metadata Field (Date Taken including the CR3 time-zone case from commit 454d78b, Camera, Lens, Focal Length, Exposure Time, ISO, Aperture, Resolution) with the current adapter.
- [ ] Measure time per Photo for a folder of RAW Photos, compared with the current parser.
- [ ] Record the decision in a short ADR or in the Comments here. If adopted, open a follow-up ticket for the switch, and state whether the LibRaw metadata fallback is still needed.
