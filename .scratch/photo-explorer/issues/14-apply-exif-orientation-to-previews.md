# 14: Apply EXIF Orientation to previews

**What to build:** Show portrait and rotated Photos the right way up in the preview panel and Pile preview.

**Blocked by:** None.

**Status:** resolved

No code applies EXIF Orientation to embedded or ordinary JPEG previews. First confirm the bug with a real portrait shot from a camera (RAW + JPEG) and a phone JPEG; close this ticket if they already display correctly.

- [x] Ordinary JPEG Photos use their own EXIF Orientation tag (values 1–8, including mirrored ones).
- [x] Embedded RAW previews use the Orientation of the RAW Photo's main IFD/metadata, because the embedded JPEG usually has no reliable tag of its own (the spec ignores EXIF inside embedded previews).
- [x] Developed RAW previews are not rotated twice (LibRaw already applies orientation with `UserFlip: -1`).
- [x] Resolution in the Metadata Fields keeps meaning the stored full image dimensions; only the preview is rotated.
- [x] Adapter tests cover at least orientations 1, 3, 6 and 8 using fixtures or tag-modified copies of fixtures.

## Comments

- Triage confirmed with local `test-data/portrait.CR2` (IFD0 Orientation 8, previously shown sideways). Fixed in `internal/adapters/preview/orientation.go`: ordinary JPEGs use their own APP1 Orientation (pre-SOS only); RAW embedded previews use the container's main Orientation (TIFF IFD0, CR3 CMT1, RAF header JPEG); all eight values incl. mirrored ones are applied and orientation 1 keeps the original bytes. Developed previews and the metadata Resolution are untouched. Tests in `orientation_test.go` build tag-modified fixtures at test time (marked JPEG for 1–8, minimal TIFF RAW for 1–8, patched CR3 for 1/3/6/8) plus a skip-if-missing check of the real CR2s.
