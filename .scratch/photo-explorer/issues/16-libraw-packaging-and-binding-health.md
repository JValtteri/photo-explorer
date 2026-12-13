# 16: Make LibRaw packaging portable and check the binding's health

**What to build:** A v1 tar.gz that runs on Linux distributions with a different LibRaw version than the build machine, and a confirmed plan for the go-libraw binding.

**Blocked by:** None.

**Status:** resolved

The release workflow builds against Ubuntu's `libraw-dev` and links it dynamically. LibRaw changes its shared-library version number between releases, so the binary can fail to start on other distributions. `github.com/strawberryworks/go-libraw` is a small v0.x cgo binding.

- [x] The release build either links LibRaw statically (with its dependencies such as lcms2, jpeg and zlib as needed), or bundles the matching `.so` with an `$ORIGIN` rpath in the tar.gz.
- [x] The README and the tarball record LibRaw's licence obligations (LGPL-2.1/CDDL) for the chosen linking mode.
- [ ] The release workflow checks the result, for example `ldd` showing no system `libraw`, or running the binary in a container for another distribution.
- [x] Record the binding's maintenance state (recent commits, issues, LibRaw versions supported) in the Comments, with a fallback plan (fork or vendor a small cgo shim) if it looks unmaintained.

## Comments

- Chose static linking over a bundled `.so` with an `$ORIGIN` rpath: one self-contained binary, no loader/rpath edge cases, and libjpeg's soname differs between distributions too (`libjpeg.so.8` on Ubuntu, `.so.62` on Debian/Fedora), so bundling would mean shipping three `.so` files anyway. `scripts/package.sh` writes a temporary `libraw.pc` naming `libraw.a`, `liblcms2.a` and `libjpeg.a` (GPL-3 lcms2 plugins deliberately not linked), builds with a private `GOCACHE` because Go's build cache does not key cgo packages on pkg-config output (a shared cache reused the dynamic go-libraw build, and vice versa), and fails if `readelf` still shows a shared libraw/lcms2/libjpeg. libstdc++, libgomp and glibc stay dynamic (stable sonames). `PHOTO_EXPLORER_LIBRAW=dynamic` keeps the old behaviour for local packaging.
- Licence: LibRaw is distributed under its CDDL-1.0 arm (no relinking requirement). The tarball ships `THIRD-PARTY-NOTICES.md` (with the linked LibRaw and distro package versions appended at build time) and `licenses/` (LibRaw CDDL + LGPL texts, lcms2 and libjpeg-turbo Debian copyright files, go-libraw MIT). CDDL source availability is met by pointing at the unmodified distro source package/upstream release plus an on-request offer; attaching the LibRaw source tarball to each release would be stricter if wanted.
- Verified locally with Debian 13's `libraw-dev`/`liblcms2-dev`/`libjpeg62-turbo-dev` archives (LibRaw 0.21.4): headless package has no libraw/lcms2/libjpeg in `NEEDED`, the smoke run lists the fixture, the CR3 develop test passes against static LibRaw, and the workflow's new check step passes on that tarball. The desktop (`-tags fyne`) static build, Ubuntu's archive paths and the workflow itself are only provable in CI (no GL/X11 headers here), so the workflow box stays unticked. Running the binary in another distribution's container was not done.
- go-libraw health (checked 2026-12-14): the module proxy has v0.1.0 (2026-06-17), v0.2.0 (2026-06-19) and v0.3.0 (2026-06-27), nothing since. `github.com/strawberryworks/go-libraw` now returns 404 on GitHub (repository deleted or made private), so commits and issues can no longer be inspected; the `strawberryworks` organisation (created 2026-06-20) has one public repo, `libraw-patches`. Docs claim LibRaw 0.21+ (headers baselined on 0.22.1) on Linux/macOS, CI against Ubuntu `libraw-dev` and Homebrew. Verdict: effectively unmaintained/unavailable upstream; builds keep working from proxy.golang.org and `go.sum`, and the code is MIT-licensed. Fallback plan: vendor the v0.3.0 module source (or replace it with a small in-repo cgo shim covering the ~6 calls used by `develop_libraw.go` and `fallback_libraw.go`). Split into ticket 20.

