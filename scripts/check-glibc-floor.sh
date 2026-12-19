#!/usr/bin/env bash
# Fail when BINARY requires a GLIBC symbol version newer than the target
# floor. glibc is backward-compatible in one direction only: a binary linked
# against a newer glibc cannot run on an older distro.
set -euo pipefail

binary="${1:?usage: check-glibc-floor.sh BINARY [FLOOR]}"
floor="${2:-2.41}" # Debian 13 (trixie) ships glibc 2.41.

# Only the "needs" section records what the binary requires; a "definition"
# section (on a shared library) records what it provides and must not count.
versions="$(readelf --version-info "$binary" \
  | awk '/^Version needs section/ { needed=1; next } /^Version [a-z]+ section/ { needed=0 } needed' \
  | grep -oE 'GLIBC_[0-9]+(\.[0-9]+)+' \
  | sort -uV || true)"
if [[ -z "$versions" ]]; then
  # A fully static binary, or one with no versioned glibc symbols, has no
  # glibc floor at all; that is more portable, not a failure.
  echo "$binary has no versioned GLIBC requirements (nothing newer than GLIBC_$floor)"
  exit 0
fi
highest="$(printf '%s\n' "$versions" | tail -1)"

if [[ "$(printf '%s\n' "GLIBC_$floor" "$highest" | sort -V | tail -1)" != "GLIBC_$floor" ]]; then
  echo "$binary requires $highest, newer than the target $floor" >&2
  exit 1
fi

echo "$binary requires at most $highest (target GLIBC_$floor)"
