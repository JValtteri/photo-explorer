#!/usr/bin/env bash
# Build a tar.gz package containing the binary, a .desktop entry, an icon and
# third-party notices. LibRaw and its codec dependencies are linked statically
# by default so the binary does not depend on the build machine's LibRaw soname.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="${1:-0.1.0}"
dist="$root/dist"
stage="$dist/photo-explorer-$version"
archive="$dist/photo-explorer-$version.tar.gz"
libraw_link="${PHOTO_EXPLORER_LIBRAW:-static}"

# static_archive NAME PKG: absolute path of libNAME.a, looked up in the libdir
# pkg-config reports for PKG, then in the C compiler's search path.
static_archive() {
  local name="$1" pkg="$2" dir candidate
  dir="$(pkg-config --variable=libdir "$pkg" 2>/dev/null || true)"
  candidate="$dir/lib$name.a"
  if [[ -n "$dir" && -f "$candidate" ]]; then
    echo "$candidate"
    return
  fi
  candidate="$("${CC:-cc}" -print-file-name="lib$name.a")"
  if [[ "$candidate" == /* && -f "$candidate" ]]; then
    echo "$candidate"
    return
  fi
  echo "static archive lib$name.a not found (install the $pkg development package)" >&2
  exit 1
}

# Write a libraw_r.pc that names the thread-safe LibRaw, lcms2 and libjpeg
# static archives. cgo reads it through pkg-config, so the in-repo binding
# (internal/adapters/libraw) links them into the binary while glibc, libstdc++
# and libgomp stay dynamic (stable sonames on all distros).
write_static_libraw_pc() {
  local dir="$1" lib archive
  local -a archives=()
  # Every -l in libraw_r.pc gets a static archive, so a new lcms2 component
  # (Debian 13 splits out liblcms2_fast_float and liblcms2_threaded) cannot be
  # silently dropped from the link. Fail on an unknown library instead.
  local -A pkg_for=(
    [raw_r]=libraw_r
    [lcms2]=lcms2
    [lcms2_fast_float]=lcms2
    [lcms2_threaded]=lcms2
    [jpeg]=libjpeg
  )
  if ! pkg-config --exists libraw_r; then
    echo "pkg-config cannot find libraw_r; install libraw-dev" >&2
    exit 1
  fi
  for lib in $(pkg-config --static --libs-only-l libraw_r); do
    lib="${lib#-l}"
    case "$lib" in
      raw_r|lcms2|lcms2_fast_float|lcms2_threaded|jpeg)
        archives+=("$(static_archive "$lib" "${pkg_for[$lib]}")")
        ;;
      stdc++|m|pthread|gomp)
        # Compiler/runtime libraries stay dynamic (stable sonames).
        archives+=("-l$lib")
        ;;
      *)
        echo "libraw needs unexpected library -l$lib; update scripts/package.sh" >&2
        exit 1
        ;;
    esac
  done
  if [[ ${#archives[@]} -eq 0 ]]; then
    echo "libraw_r.pc lists no libraries to link" >&2
    exit 1
  fi
  cat > "$dir/libraw_r.pc" <<EOF
Name: libraw_r
Description: Thread-safe LibRaw linked statically for photo-explorer packaging
Version: $(pkg-config --modversion libraw_r)
Cflags: $(pkg-config --cflags libraw_r)
Libs: ${archives[*]} -fopenmp -pthread
EOF
}

cd "$root"
# gotk4 v0.3.1's cgo asks pkg-config for gobject-introspection-1.0; the
# in-repo shim (build/pkgconfig) provides it without libgirepository1.0-dev.
export PKG_CONFIG_PATH="$root/build/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
rm -rf "$stage" "$archive"
mkdir -p "$stage/licenses"

libraw_version="$(pkg-config --modversion libraw_r 2>/dev/null || echo unknown)"
case "$libraw_link" in
  static)
    work="$(mktemp -d)"
    trap 'rm -rf "$work"' EXIT
    mkdir "$work/pkgconfig"
    write_static_libraw_pc "$work/pkgconfig"
    export PKG_CONFIG_PATH="$work/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
    # The Go build cache does not key cgo packages on pkg-config output: a
    # shared cache would reuse a dynamic LibRaw binding build (for example from
    # go test) here, and later builds would reuse this static one.
    export GOCACHE="$work/gocache"
    ;;
  dynamic)
    # Local builds against an installed LibRaw only; not portable.
    ;;
  *)
    echo "PHOTO_EXPLORER_LIBRAW must be static or dynamic" >&2
    exit 2
    ;;
esac

go build -o "$stage/photo-explorer" ./cmd/photo-explorer

if [[ "$libraw_link" == static ]]; then
  needed="$(readelf -d "$stage/photo-explorer" | awk '/\(NEEDED\)/ { print $NF }')"
  if grep -Eq 'libraw|liblcms2|libjpeg' <<<"$needed"; then
    echo "binary still needs a shared LibRaw, lcms2 or libjpeg:" >&2
    echo "$needed" >&2
    exit 1
  fi
  # Static packaging promises a portable binary; linking against a newer
  # glibc than the target floor would make it fail to start on older distros.
  "$root/scripts/check-glibc-floor.sh" "$stage/photo-explorer" \
    "${PHOTO_EXPLORER_GLIBC_FLOOR:-2.41}"
fi

cp README.md "assets/io.github.jvaltteri.PhotoExplorer.desktop" assets/icon.png "$stage/"
cp assets/licenses/* "$stage/licenses/"
{
  cat assets/THIRD-PARTY-NOTICES.md
  echo
  echo "## Build information"
  echo
  echo "- LibRaw linking: $libraw_link"
  echo "- LibRaw version (pkg-config): $libraw_version"
  if command -v dpkg-query >/dev/null 2>&1; then
    for pkg in libraw-dev liblcms2-dev libjpeg-turbo8-dev libjpeg62-turbo-dev; do
      if pkg_version="$(dpkg-query -W -f '${Version}' "$pkg" 2>/dev/null)" && [[ -n "$pkg_version" ]]; then
        echo "- Distribution package $pkg: $pkg_version"
      fi
    done
  fi
} > "$stage/THIRD-PARTY-NOTICES.md"

tar -czf "$archive" -C "$dist" "photo-explorer-$version"
echo "$archive"
