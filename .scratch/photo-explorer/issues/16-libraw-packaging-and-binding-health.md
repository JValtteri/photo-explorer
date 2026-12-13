# 16: Make LibRaw packaging portable and check the binding's health

**What to build:** A v1 tar.gz that runs on Linux distributions with a different LibRaw version than the build machine, and a confirmed plan for the go-libraw binding.

**Blocked by:** None.

**Status:** ready-for-agent

The release workflow builds against Ubuntu's `libraw-dev` and links it dynamically. LibRaw changes its shared-library version number between releases, so the binary can fail to start on other distributions. `github.com/strawberryworks/go-libraw` is a small v0.x cgo binding.

- [ ] The release build either links LibRaw statically (with its dependencies such as lcms2, jpeg and zlib as needed), or bundles the matching `.so` with an `$ORIGIN` rpath in the tar.gz.
- [ ] The README and the tarball record LibRaw's licence obligations (LGPL-2.1/CDDL) for the chosen linking mode.
- [ ] The release workflow checks the result, for example `ldd` showing no system `libraw`, or running the binary in a container for another distribution.
- [ ] Record the binding's maintenance state (recent commits, issues, LibRaw versions supported) in the Comments, with a fallback plan (fork or vendor a small cgo shim) if it looks unmaintained.
