#!/usr/bin/env bash
# Fail when BINARY requires a GLIBC symbol version newer than the target
# floor. glibc is backward-compatible in one direction only: a binary linked
# against a newer glibc cannot run on an older distro.
set -euo pipefail

binary="${1:?usage: check-glibc-floor.sh BINARY [FLOOR]}"
floor="${2:-2.41}" # Debian 13 (trixie) ships glibc 2.41.

highest="$(readelf --version-info "$binary" \
  | grep -oE 'GLIBC_[0-9]+(\.[0-9]+)+' \
  | sort -uV \
  | tail -1 || true)"
if [[ -z "$highest" ]]; then
  echo "no versioned GLIBC references found in $binary" >&2
  exit 1
fi

if [[ "$(printf '%s\n' "GLIBC_$floor" "$highest" | sort -V | tail -1)" != "GLIBC_$floor" ]]; then
  echo "$binary requires $highest, newer than the target $floor" >&2
  exit 1
fi

echo "$binary requires at most $highest (target GLIBC_$floor)"
