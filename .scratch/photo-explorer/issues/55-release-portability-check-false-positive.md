# 55: Release "Check package portability" fails: the ldd sub-check is a false positive

**What to do:** The automatic Release workflow fails at "Check package portability" on every run. Diagnose whether the check is still relevant and fix or remove it.

**Status:** done

## Comments

- Diagnosis. The step has three assertions: (1) the binary's `readelf -d` NEEDED entries contain no libraw/liblcms2/libjpeg, (2) `ldd` resolves none of them, (3) the license/notice files are present. Assertion (1) passes — the static packaging from ticket 35 works (no such NEEDED entries). Assertion (3) passes. Assertion (2) can never pass: `ldd` prints the whole transitive closure, and the distro's GTK4 stack links libjpeg itself — on Debian trixie both `libgtk-4.so.1` and `libgdk_pixbuf-2.0.so.0` have `libjpeg.so.62` in their own NEEDED (package libjpeg62-turbo). Ubuntu's runner image behaves the same. So the grep matches the GTK dependency regardless of how photo-explorer links libjpeg, and the check fails on libraries outside the package's control.
- The check was added in 641b292 (after the v0.1/v0.2 tags), so it has never gated a published release; it has been failing on every push to main since.
- Relevance: the check's intent is still valid — the release binary must not bind to distro-specific sonames of LibRaw/lcms2/libjpeg — but the `ldd` assertion is the wrong tool for it. Anything the binary links directly shows up in its NEEDED entries, which assertion (1) already checks (and `scripts/package.sh` re-checks at build time). The `ldd` assertion is either redundant with that or a false positive, as here.
- Fix: drop the `ldd` assertion from `.github/workflows/release.yml`, keep the NEEDED and license-file checks, and comment why ldd is not used.