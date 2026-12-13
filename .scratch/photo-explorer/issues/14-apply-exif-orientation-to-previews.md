# 14: Apply EXIF Orientation to previews

**What to build:** Show portrait and rotated Photos the right way up in the preview panel and Pile preview.

**Blocked by:** None.

**Status:** needs-triage

No code applies EXIF Orientation to embedded or ordinary JPEG previews. First confirm the bug with a real portrait shot from a camera (RAW + JPEG) and a phone JPEG; close this ticket if they already display correctly.

- [ ] Ordinary JPEG Photos use their own EXIF Orientation tag (values 1–8, including mirrored ones).
- [ ] Embedded RAW previews use the Orientation of the RAW Photo's main IFD/metadata, because the embedded JPEG usually has no reliable tag of its own (the spec ignores EXIF inside embedded previews).
- [ ] Developed RAW previews are not rotated twice (LibRaw already applies orientation with `UserFlip: -1`).
- [ ] Resolution in the Metadata Fields keeps meaning the stored full image dimensions; only the preview is rotated.
- [ ] Adapter tests cover at least orientations 1, 3, 6 and 8 using fixtures or tag-modified copies of fixtures.
