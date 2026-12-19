# 56: Release binary requires GLIBC_2.43 and fails on Debian 13

**What to do:** Make GitHub's automatic release build produce a binary that starts on Debian 13 (glibc 2.41), and stop regressions from shipping.

**Status:** done

## Comments

- Diagnosis. `runs-on: ubuntu-latest` moved from Ubuntu 24.04 (glibc 2.39) to Ubuntu 26.04 (glibc 2.43) in November 2026. The cgo-linked binary is dynamically linked against libc/libm; glibc 2.43 re-versioned common math symbols, so a build on that runner requires `GLIBC_2.43` and the loader refuses to start it on glibc 2.41. Go 1.26 is not the cause: a local Go 1.26 binary built on Debian 13 requires at most `GLIBC_2.38`.
- Fix. Pin the release job to `ubuntu-24.04` so the build baseline's glibc (2.39) is below the target floor, and add `scripts/check-glibc-floor.sh` to both `scripts/package.sh` (static packaging) and the workflow's portability step, with a floor of 2.41 (Debian 13). The check reads the binary's highest `GLIBC_*` version requirement with `readelf --version-info` and fails when it exceeds the floor; `PHOTO_EXPLORER_GLIBC_FLOOR` overrides it locally.
- Verification. The check passes on the existing locally built package (highest `GLIBC_2.38`) and fails on a copy patched to require `GLIBC_2.43`, reproducing the user's exact symptom. The pinned CI build cannot be reproduced locally without Docker; the workflow will confirm it on the next push.
- Longer term: pinning a runner label still tracks that image's package updates. If the project needs to support older distros than Debian 13, build inside a pinned container (for example `ubuntu:22.04`) and lower the floor.
