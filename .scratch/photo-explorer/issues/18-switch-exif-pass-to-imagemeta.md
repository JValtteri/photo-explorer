# 18: Switch the standard EXIF pass to imagemeta

**What to build:** Replace the hand-written parser in `internal/adapters/metadata/tiff.go` with `github.com/evanoberholster/imagemeta`, reading Photos by offset through the FileSystem port.

**Blocked by:** 11: Random-access reads through the FileSystem port. Reason: imagemeta reads by offset through `io.NewSectionReader` over the port's `io.ReaderAt`, and this ticket takes over reading metadata by offset (moved from 11).

**Status:** ready-for-agent

Ticket 15 found that imagemeta matches every Metadata Field of the current adapter on the corpus. It also reads the CR3 Lens, Focal Length, Exposure Time, ISO and Aperture that the hand-written pass misses, and it is about 150–450× faster per RAW Photo (about 0.08 ms against 12–17 ms, reading about 70 KiB instead of 8 MiB). See the comparison in 15's Comments.

- [ ] Add imagemeta to `go.mod`. Pin v1.0.x while the module stays on `go 1.26`; v1.1.0 requires `go 1.27`.
- [ ] Map `exif.Exif` to `core.Metadata` in the adapter, with no imagemeta types outside `internal/adapters/metadata`. Camera comes from `cameraName(IFD0.Make, IFD0.Model)`. Lens is LensModel, falling back to LensMake. ISO is ISOSpeedRatings, falling back to the other sensitivity tags. Resolution is PixelX/YDimension, falling back to IFD0 ImageWidth/Height.
- [ ] Date Taken keeps the existing convention: the EXIF wall clock as UTC with no offset applied and no subseconds. The canon.jpg (-08:00) and CR3 (+02:00, commit 454d78b) tests keep their current expected values.
- [ ] float32 values are normalised (shortest float32 decimal), so the existing tests still see exactly 1/80, 2.8 and 28, and the display shows "f/2.8".
- [ ] Delete `tiff.go` and its helpers. JPEG EXIF after the first SOS (preview-only.jpg) stays ignored, and a JPEG without EXIF still yields an error with blank fields.
- [ ] Keep the LibRaw metadata fallback, but only for RAW Photos the library cannot read. imagemeta has no RAF or ORF support and no explicit PEF support. Calling LibRaw for CR2/CR3/NEF/ARW/DNG/RW2 after imagemeta already filled every Photo field wastes about 20 ms per Photo, so skip the fallback when the EXIF pass already has all eight Photo fields. Update the CR3 fallback test, which now sees the fields from EXIF.
- [ ] A test with the counting fake from 11 proves that metadata for a large RAW Photo is read without reading the whole File.
