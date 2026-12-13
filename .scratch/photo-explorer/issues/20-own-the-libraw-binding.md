# 20: Own the LibRaw binding

**What to build:** Photo Explorer builds without depending on the vanished `github.com/strawberryworks/go-libraw` repository.

**Blocked by:** None.

**Status:** resolved

Ticket 16 found that the go-libraw GitHub repository now returns 404; only the module proxy copy of v0.3.0 (MIT) remains, so bugs and new LibRaw releases will not be picked up upstream. The app uses a handful of calls (`NewProcessor`, open/unpack/process, processed image, metadata) from `internal/adapters/preview/raw/develop_libraw.go` and `internal/adapters/metadata/fallback_libraw.go`.

Options:
- Vendor v0.3.0 under `third_party/` with a `replace` directive, keeping its MIT licence and LibRaw notices.
- Replace it with a small in-repo cgo shim covering only the calls used (fewer lines to own, same `pkg-config: libraw` link so ticket 16's static packaging still applies).

**Decision (user, 2026-12-14):** write a small in-repo cgo binding (option B in the review); do not vendor go-libraw.

- [x] A small cgo package (e.g. `internal/adapters/libraw`) wraps only what the app uses: create/close a processor, open a buffer, unpack, set the output params the developer owns (camera WB, camera matrix, output colour space, 8-bit output, half size, user flip) while keeping LibRaw's other defaults, dcraw_process, make the processed memory image, and read the metadata the fallback needs. Errors carry LibRaw's message; every C allocation is freed; no C types leak out of the package.
- [x] `github.com/strawberryworks/go-libraw` is removed from go.mod and go.sum.
- [x] `go test ./...`, `go test -tags ci ./...` and the static release packaging still pass; the CR3 develop test and LibRaw metadata fallback tests are unchanged.
- [x] `assets/THIRD-PARTY-NOTICES.md` and the README reflect the new source of the binding.

## Comments

- Added `internal/adapters/libraw` (about 250 lines of cgo, one file plus a tag-free `doc.go`): `NewProcessor`/`Close` (idempotent), `OpenBuffer` (copies input into C memory, freed on reopen, failed open and Close), `Unpack`, `SetOutputParams` (writes only WB, matrix, colour space, bps, half size and flip into the handle's own `params`, so the zero crop/grey box problem cannot occur), `DcrawProcess`, `MemImage` (copies the bitmap into Go memory and frees LibRaw's) and `Metadata`. Errors are `*libraw.Error{Op, Code, Message}` with `libraw_strerror` text; `ErrClosed` after Close. LibRaw 0.21 does not check call order in `dcraw_make_mem_image` (it renders from an unprocessed buffer), so the binding refuses `MemImage` before a successful `DcrawProcess`. Output params must be set before `OpenBuffer`: LibRaw applies half size during identification (setting it afterwards gives 1704x1136 instead of 1703x1135 for the CR3 fixture).
- Links `pkg-config: libraw_r` (thread-safe build) rather than `libraw`: metadata workers and the developer call LibRaw from concurrent goroutines, each with its own handle, and LibRaw documents `libraw_r` as the variant for that. Debian/Ubuntu `libraw-dev` and Homebrew ship `libraw_r.pc` and `libraw_r.a`; `scripts/package.sh` now writes a static `libraw_r.pc` naming `libraw_r.a`. `raw.ColorSpaceUnspecified` (0) now really keeps LibRaw's default output colour as documented, instead of selecting raw colour.
- go-libraw removed from go.mod/go.sum, its MIT licence file and notice entry, and from the release workflow's licence check. Verified: build, vet, `go test`, `-race`, `-tags ci`, `CGO_ENABLED=0 go build`, binding/develop/fallback tests against static LibRaw 0.21.4 (Debian 13 archives), the local `test-data/*.CR2` develop correctly, and headless static `scripts/package.sh` (no shared libraw/lcms2/libjpeg in `NEEDED`, smoke run works). The desktop (`-tags fyne`) build compiles here but fails to link for lack of X11 dev libraries (`-lXxf86vm`), so the desktop package is only provable in CI.
