# Metadata adapter fixture corpus

Small, checked-in files used by the adapter tests. Tests run from the
`metadata` package directory and address these files by relative path.

| File | Source | Licence | Purpose |
| --- | --- | --- | --- |
| `canon.jpg` | `github.com/hchargois/fexif@v0.1.0/testdata/canon_r6iii.jpg` | MIT | Real camera EXIF with known canonical values; expected values are taken from fexif's `golden/canon_r6iii.golden`. |
| `plain.jpg` | `github.com/jotadrilo/exif@v0.1.0/testdata/plain.jpg` | BSD-3-Clause | Ordinary JPEG without EXIF; Photo Metadata Fields must be blank. |
| `preview-only.jpg` | Generated locally by concatenating `plain.jpg` and `canon.jpg` | Derived from the two files above (MIT / BSD-3-Clause) | Has EXIF only inside an embedded preview JPEG following the outer image's SOS; must be ignored. |
| `RAW_CANON_R6.CR3` | `github.com/strawberryworks/go-libraw@v0.3.0/testdata/RAW_CANON_R6.CR3` (originally raw.pixls.us) | CC0 1.0 | Real camera RAW Photo with an embedded JPEG; used to test standard EXIF in CR3, partial reads and the LibRaw fallback. |
| `corrupt.jpg` | Generated locally | n/a | Truncated EXIF segment; graceful blank-fields failure. |
| `notes.txt` | Generated locally | n/a | Non-photo File; unsupported by the metadata adapter. |

`preview-only.jpg` is regenerated with:

```
cat testdata/fixtures/plain.jpg testdata/fixtures/canon.jpg > testdata/fixtures/preview-only.jpg
```
