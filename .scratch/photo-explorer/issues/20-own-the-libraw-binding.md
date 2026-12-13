# 20: Own the LibRaw binding

**What to build:** Photo Explorer builds without depending on the vanished `github.com/strawberryworks/go-libraw` repository.

**Blocked by:** None.

**Status:** ready-for-agent

Ticket 16 found that the go-libraw GitHub repository now returns 404; only the module proxy copy of v0.3.0 (MIT) remains, so bugs and new LibRaw releases will not be picked up upstream. The app uses a handful of calls (`NewProcessor`, open/unpack/process, processed image, metadata) from `internal/adapters/preview/raw/develop_libraw.go` and `internal/adapters/metadata/fallback_libraw.go`.

Options:
- Vendor v0.3.0 under `third_party/` with a `replace` directive, keeping its MIT licence and LibRaw notices.
- Replace it with a small in-repo cgo shim covering only the calls used (fewer lines to own, same `pkg-config: libraw` link so ticket 16's static packaging still applies).

**Decision (user, 2026-12-14):** write a small in-repo cgo binding (option B in the review); do not vendor go-libraw.

- [ ] A small cgo package (e.g. `internal/adapters/libraw`) wraps only what the app uses: create/close a processor, open a buffer, unpack, set the output params the developer owns (camera WB, camera matrix, output colour space, 8-bit output, half size, user flip) while keeping LibRaw's other defaults, dcraw_process, make the processed memory image, and read the metadata the fallback needs. Errors carry LibRaw's message; every C allocation is freed; no C types leak out of the package.
- [ ] `github.com/strawberryworks/go-libraw` is removed from go.mod and go.sum.
- [ ] `go test ./...`, `go test -tags ci ./...` and the static release packaging still pass; the CR3 develop test and LibRaw metadata fallback tests are unchanged.
- [ ] `assets/THIRD-PARTY-NOTICES.md` and the README reflect the new source of the binding.
