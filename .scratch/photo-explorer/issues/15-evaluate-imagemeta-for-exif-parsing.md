# 15: Evaluate imagemeta in place of the hand-written EXIF parser

**What to build:** A decision on whether a maintained pure-Go metadata library should replace `internal/adapters/metadata/tiff.go`, and possibly the LibRaw metadata fallback.

**Type:** research

**Blocked by:** None. If adopted, do it before or together with 11.

**Status:** resolved

The metadata adapter has a hand-written TIFF/EXIF/ISOBMFF parser (about 400 lines), with LibRaw as a cgo fallback. `github.com/evanoberholster/imagemeta` claims pure-Go support for CR2, CR3, NEF, ARW, DNG, RAF, RW2, ORF, PEF, JPEG and more.

- [x] Check the library's maintenance state, licence and API, and whether it works with an `io.ReaderAt` from the FileSystem port.
- [x] Run it against the checked-in fixture corpus and compare every Metadata Field (Date Taken including the CR3 time-zone case from commit 454d78b, Camera, Lens, Focal Length, Exposure Time, ISO, Aperture, Resolution) with the current adapter.
- [x] Measure time per Photo for a folder of RAW Photos, compared with the current parser.
- [x] Record the decision in a short ADR or in the Comments here. If adopted, open a follow-up ticket for the switch, and state whether the LibRaw metadata fallback is still needed.

## Comments

**Decision: adopt `github.com/evanoberholster/imagemeta` for the standard EXIF pass; keep LibRaw only as the fallback for formats imagemeta does not read.** Follow-up: 18. No ADR: the metadata path in ADR-0002 (standard EXIF first, LibRaw-normalised fallback, embedded-preview EXIF ignored) stays the same; only the library behind the EXIF pass changes.

- **Maintenance and licence:** MIT. v1.0.0 (May 2026) and v1.1.0 (Sep 2026) on the Go proxy, so it is active. v1.1.0 needs `go 1.27`; v1.0.0 needs `go 1.24`, builds with our `go 1.26`, and gave the same values on the corpus. Dependencies: `pkg/errors`, `tinylib/msgp`, `philhofer/fwd`. The README says LLMs helped write the code.
- **API:** `imagemeta.Decode(io.ReadSeeker) (exif.Exif, error)`, with typed `IFD0`/`ExifIFD` structs, `SelectedDate()` and `IFD0.Orientation`. It works with an `io.ReaderAt` via `io.NewSectionReader(ra, 0, size)`. With a counting `ReaderAt` it read about 72 KiB in 18 `ReadAt` calls for a 34 MB CR2, and 68 KiB in 2 calls for the 5 MB CR3. That suits ticket 11 and network adapters.
- **Formats:** it recognises JPEG, TIFF, CR2, CR3, CRW, DNG, NEF, ARW, RW2, HEIF/AVIF and PNG. It has **no RAF or ORF support, and no explicit PEF support** (PEF may pass as plain TIFF; not verified). The ticket's claim of RAF/ORF/PEF support is wrong.
- **Robustness:** 9,000 truncated or byte-flipped variants of canon.jpg, the CR3 and a CR2 caused no panics or hangs.

Corpus comparison. "Current" means the hand-written EXIF pass alone (`tiff.go`); "+LibRaw" means the default cgo Reader. imagemeta values are raw library output.

| Photo / field | Current EXIF | Current +LibRaw | imagemeta |
| --- | --- | --- | --- |
| canon.jpg Date Taken | 2025-12-09 15:47:02 (wall clock as UTC) | same | 15:47:02.61 **-08:00** (OffsetTime applied) |
| canon.jpg Exposure / Aperture | 0.0125 / 2.8 | same | float32: 0.012500000186 / 2.799999952 |
| canon.jpg Camera, Lens, Focal, ISO, Resolution | R6 Mark III, RF24-70mm, 28, 100, 6960×4640 | same | same |
| CR3 Date Taken (454d78b case) | 2021-05-12 12:21:21 | same | 12:21:21.92 **+02:00** |
| CR3 Camera, Resolution | Canon EOS R6, 3408×2272 | same | same |
| CR3 Lens, Focal, Exposure, ISO, Aperture | **blank** (CMT2 not read as ExifIFD) | RF70-200mm, 200, 1/4, 100, f/25 (from LibRaw) | RF70-200mm, 200, 1/4, 100, f/25 (**pure Go**) |
| portrait.CR2 (all eight fields) | 23:36:58, EOS 70D, EF70-200mm f/2.8L IS USM, 70, 1/10, 12800, 2.8, 5472×3648 | same | same apart from float32 (0.1000000015, 2.799999952) and .61 subseconds; Orientation 8 (Rotate 270 CW) |
| landscape.CR2 (all eight fields) | 23:36:52, same body/lens, 70, 1/13, 12800, 2.8, 5472×3648 | same | same apart from float32; Orientation 1 |
| plain.jpg / preview-only.jpg | error, blank | error, blank | no error, blank (embedded preview EXIF correctly ignored) |
| corrupt.jpg / notes.txt | error | error | error |
| **Time per Photo** (warm cache) CR2 / CR3 / JPEG | 14–17 ms / 12 ms / 0.19 ms | 36 ms / 26 ms / 0.16 ms | **0.08 ms / 0.07 ms / 0.08 ms** |

The current RAW time is mostly spent reading the 8 MiB prefix; LibRaw adds about 20 ms per RAW Photo. imagemeta is 150–450× faster per RAW Photo and gets the CR3 fields without LibRaw.

Gaps the adapter must handle during the switch (they are not reasons to reject):
1. **Date Taken:** imagemeta attaches the EXIF OffsetTime zone and subseconds. Our convention (454d78b, `parseExifTime`) keeps the wall clock as UTC, so rebuild `time.Date(y, m, d, h, min, s, 0, time.UTC)` from the returned value.
2. **float32 values:** Exposure Time, Aperture and Focal Length are float32. Convert through `strconv.FormatFloat(float64(v), 'g', -1, 32)` before parsing as float64. Otherwise `FormatNumber` shows "f/2.799999952316284".
3. **Camera and Lens:** build Camera with the existing `cameraName(IFD0.Make, IFD0.Model)`. `CameraMake()` returns only the brand. Keep the LensModel→LensMake fallback and the ISO→SensitivityType/REI fallback.
4. **Blank results:** a JPEG without EXIF returns no error, so the Reader's `HasPhotoValues` check must still turn that into an error.
