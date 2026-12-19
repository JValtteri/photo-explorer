# 56: Release binary requires GLIBC_2.43 and fails on Debian 13

**What to do:** Make GitHub's automatic release build produce a binary that starts on Debian 13 (glibc 2.41), and stop regressions from shipping.

**Status:** done

## Comments

- Diagnosis. `runs-on: ubuntu-latest` moved from Ubuntu 24.04 (glibc 2.39) to Ubuntu 26.04 (glibc 2.43) in November 2026. The cgo-linked binary is dynamically linked against libc/libm; glibc 2.43 re-versioned common math symbols, so a build on that runner requires `GLIBC_2.43` and the loader refuses to start it on glibc 2.41. Go 1.26 is not the cause: a local Go 1.26 binary built on Debian 13 requires at most `GLIBC_2.38`.
- Fix. Pin the release job to `ubuntu-24.04` so the build baseline's glibc (2.39) is below the target floor, and add `scripts/check-glibc-floor.sh` to both `scripts/package.sh` (static packaging) and the workflow's portability step, with a floor of 2.41 (Debian 13). The check reads the binary's highest `GLIBC_*` version requirement with `readelf --version-info` and fails when it exceeds the floor; `PHOTO_EXPLORER_GLIBC_FLOOR` overrides it locally.
- Verification. The check passes on the existing locally built package (highest `GLIBC_2.38`) and fails on a copy patched to require `GLIBC_2.43`, reproducing the user's exact symptom. The pinned CI build cannot be reproduced locally without Docker; the workflow will confirm it on the next push.
- Follow-up. Pinning `ubuntu-24.04` made the Package step fail with `static archive liblcms2.a not found`: Ubuntu 24.04 and 22.04 `liblcms2-dev` ship only the shared library; Ubuntu 26.04 added the static archive but has the too-new glibc. Debian 13's `liblcms2-dev` contains `liblcms2.a`, and its `libraw-dev` contains `libraw_r.a`, so the release job now builds inside a `debian:trixie` container. The runner host no longer determines the ABI floor.
- Running the container as root exposed ticket 57: a folder-size test assumed a non-root user and failed in the Verify step.
- Longer term: if the project needs to support older distros than Debian 13, use an older base image that still has static codec archives (or build them from source) and lower the floor.
