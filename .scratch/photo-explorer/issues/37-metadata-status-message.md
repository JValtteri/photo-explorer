# 37: Status bar — photo-detail messages are not errors, stay one line and clear

**What the user saw:** The bottom-left status shows "filename.jpg: no Photo metadata found" and stays after the file is deselected. With several photos selected, the status joins every file's message and wraps to several lines. A PNG without EXIF is reported as an error: `read metadata from X.png: parse EXIF in "...": error no Exif`. The same text is logged many times.

**Blocked by:** 33

**Status:** done

- [x] A file with no EXIF, such as a PNG or a JPEG without EXIF, counts as "no Photo metadata", not as a read error. Fix this in the metadata adapter if that is where the error comes from, with an adapter test.
- [x] Missing metadata is not shown as a status message at all; the blank columns already say it. Only real read errors are reported.
- [x] Read errors are summarised in one line (e.g. "Couldn't read photo details for 2 files"), and the full text goes to the log once, not on every update.
- [x] The status label is always a single line and ellipsizes; it never grows the status bar.
- [x] A message about a file clears when the selection or folder changes.
- [x] Unit or smoke checks cover these.

## Comments

- Done. The metadata adapter returns `core.ErrNoPhotoMetadata` for EXIF-less PNGs/JPEGs (imagemeta's ErrNoExif, or no values), with or without LibRaw; a RAW lacking LibRaw stays a read error. Core skips that error; `Explorer.Status()` is now a one-line count ("Couldn't read photo details for N files"), with full text in `MetadataProblems()` and per-batch `MetadataUpdate.Problems`, which the GTK UI logs once. The status label is single-line, folds newlines and ellipsizes; status is logged only when it changes. File messages (photo-details summary, open errors) clear when the selected Paths or the Folder change; operation messages stay. Covered by adapter, core and localfs tests plus a new `smokeStatus` step (SMOKE PASS).
