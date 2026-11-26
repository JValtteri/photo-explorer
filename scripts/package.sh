#!/usr/bin/env bash
# Build a tar.gz package containing the binary, a .desktop entry and an icon.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="${1:-0.1.0}"
dist="$root/dist"
stage="$dist/photo-explorer-$version"
archive="$dist/photo-explorer-$version.tar.gz"
mode="${PHOTO_EXPLORER_BUILD:-auto}"

case "$mode" in
  desktop)
    tags=fyne
    ;;
  headless)
    tags=""
    ;;
  auto)
    if pkg-config --exists gl x11 xrandr xinerama xcursor 2>/dev/null; then
      tags=fyne
    else
      echo "note: native Fyne build libraries are unavailable; building the headless fallback" >&2
      tags=""
    fi
    ;;
  *)
    echo "PHOTO_EXPLORER_BUILD must be auto, desktop or headless" >&2
    exit 2
    ;;
esac

cd "$root"
rm -rf "$stage" "$archive"
mkdir -p "$stage"

if [[ -n "$tags" ]]; then
  go build -tags "$tags" -o "$stage/photo-explorer" ./cmd/photo-explorer
else
  go build -o "$stage/photo-explorer" ./cmd/photo-explorer
fi

cp README.md assets/photo-explorer.desktop assets/icon.png "$stage/"
tar -czf "$archive" -C "$dist" "photo-explorer-$version"
echo "$archive"
