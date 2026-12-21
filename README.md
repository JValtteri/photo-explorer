# Photo Explorer <img src="assets/icon.png" width=40></img>

## A Linux file explorer with photo metadata support

This is a Linux file explorer built specifically to address lack of photo metadata support on common file explorers available for Linux. **Photo Explorer** offers the ability to have photo metadata in the sortable columns in detail view, as well as a preview pane.

![screenshot1](images/photo-explorer-screenshot2.png)

Thumbnail view is supported too.

![screenshot2](images/photo-explorer-screenshot3.png)

## Shows real folder sizes

The explorer also shows the real size of the selected folder and all folders listed in the directory. This makes it easy to track down what's eating up your disk space, regardless if it's your photos or not.

![screenshot3](images/screenshot-calculated-size.png)

I don't know why this isn't a thing on modern explorers already, since the calculation is reasonably fast on modern Linux.

## Installing

See [**Releases**](https://github.com/JValtteri/photo-explorer/releases) to download a tar.gz archive.

## Technical stuff

This app is built with **Go** and **GTK4** (gotk4).

To see how to build the project locally (in case the prebuilt binary isn't compatible with your system) see [**commands**](#commands) section below.

---

> **Content below is AI generated and not very human friendly -- pending human review and rewrite.**

---

## Program Layout

- `internal/core` — domain types, ports and listing logic; no UI toolkit and no
  operating-system filesystem calls.
- `internal/adapters/localfs` — `FileSystem` port implementation using the
  local filesystem.
- `internal/adapters/metadata` — `MetadataReader` port implementation: standard
  EXIF first (`github.com/evanoberholster/imagemeta`, reading by offset through
  the `FileSystem` port), injectable normalised fallback second, used only when
  EXIF leaves Photo fields blank (for example RAF/ORF).
- `internal/adapters/config` — `Configuration` port implementation storing JSON
  under the XDG config location.
- `internal/adapters/preview` — `Previewer` port implementation: embedded JPEGs
  for ordinary and RAW **Photos**, with an injectable RAW developer.
- `internal/adapters/libraw` — the app's own minimal cgo binding to LibRaw's C
  API (open a buffer, unpack, output options, process, bitmap, metadata).
- `internal/adapters/preview/raw` — on-demand LibRaw development with camera
  white balance, camera colour matrix, sRGB, camera orientation and half size.
- `internal/gtkui` — the GTK4 UI (gotk4): window, folder tree, detail view,
  preview panel, preferences window and a GIO `FileSystem` adapter.
- `cmd/photo-explorer` — launches the GTK4 UI: `photo-explorer [-folder F] [F]`,
  `-smoke` runs automated checks against the live window (see
  `docs/MANUAL-CHECKS.md`).

## Commands

The GTK4 UI needs `libgtk-4-dev` and RAW support needs `libraw-dev` (both with
`pkg-config`; on Debian/Ubuntu `sudo apt install libgtk-4-dev libraw-dev
pkg-config`). gotk4 v0.3.1 asks pkg-config for
`gobject-introspection-1.0`; `build/pkgconfig/` shims it, so prefix builds
with `PKG_CONFIG_PATH=$PWD/build/pkgconfig` (or install
`libgirepository1.0-dev`). The first build compiles gotk4 for about 10 minutes.

```sh
go test ./...                         # core, adapters, GTK4 UI and XDG config tests
go build ./...                        # GTK4 UI, real LibRaw developer
go build -tags ci ./...               # stub RAW developer, no LibRaw headers needed
go vet ./...
```

Run the app on a start **Folder** (defaults to the home Folder):

```sh
go build -o photo-explorer ./cmd/photo-explorer
./photo-explorer -folder /path/to/folder
```

`-smoke` runs automated checks against the live window and exits; with no
start Folder it opens the project checkout (a small, static fixture) when run
from inside one, else the home Folder. See `docs/MANUAL-CHECKS.md`.

Go 1.26 and cgo are required for RAW development. On Debian/Ubuntu install
`libraw-dev` and `pkg-config` so the in-repo binding (`internal/adapters/libraw`)
can find LibRaw 0.21+ through `pkg-config libraw_r`. It links the thread-safe
`libraw_r` because metadata workers and the developer call LibRaw from
concurrent goroutines (one handle each). Where only the runtime is installed,
point `PKG_CONFIG_PATH` at a local `libraw_r.pc` naming a LibRaw header tree
(containing `libraw/libraw.h`) and the installed soname (for example
`-l:libraw_r.so.23`). The `ci` build tag replaces
the developer with a stub that reports `preview.ErrDevelopmentUnavailable`;
embedded previews still work and no native LibRaw headers are needed.

Development builds (`go build`, `go test`) link the system LibRaw dynamically.
Release packages link it statically; see Packaging.

## Packaging

```sh
./scripts/package.sh [version]
```

Packaging builds `./cmd/photo-explorer` (the GTK4 UI). The archive contains the
binary, `io.github.jvaltteri.PhotoExplorer.desktop`, `icon.png`,
`THIRD-PARTY-NOTICES.md` and a `licenses/` folder. The desktop entry is named
after the GTK application ID (`io.github.jvaltteri.PhotoExplorer`) and carries
the matching `StartupWMClass`, so Wayland compositors can show the app icon.
The build needs the GTK 4 dev packages (`libgtk-4-dev`) and the
gobject-introspection shim in `build/pkgconfig/` on `PKG_CONFIG_PATH`, which
`scripts/package.sh` sets itself.

LibRaw changes its soname between releases (`libraw.so.23` for 0.21, and so
on), and libjpeg's soname differs between distributions, so packaging links
LibRaw, lcms2 and libjpeg statically. It needs their static archives
(`libraw-dev`, `liblcms2-dev` and `libjpeg-dev` on Debian/Ubuntu), writes a
temporary `libraw_r.pc` naming every static archive `pkg-config --static
--libs-only-l libraw_r` reports — including Debian 13's `liblcms2.a`,
`liblcms2_fast_float.a` and `liblcms2_threaded.a` — builds with a private
`GOCACHE` (Go's build cache does not track pkg-config output) and fails if the
binary still needs a shared `libraw`, `liblcms2` or `libjpeg`. glibc,
libstdc++, libgomp and the GTK4 libraries stay dynamic.
`PHOTO_EXPLORER_LIBRAW=dynamic` skips the static link for local packaging
without the static archives; such an archive is not portable.

The dynamic glibc link also sets a floor: a binary built against glibc 2.43
cannot start on Debian 13 (glibc 2.41), even with all other dependencies
static. Packaging therefore checks the binary's highest `GLIBC_*` symbol
version and fails when it exceeds `PHOTO_EXPLORER_GLIBC_FLOOR` (default `2.41`).
A binary with no versioned glibc symbols (for example a fully static one) has
no floor and passes. Build release packages on a distro with glibc at or below
that floor. Note that Ubuntu 24.04 has a suitable glibc but its `liblcms2-dev`
has no `liblcms2.a`, so static packaging there fails; Debian 13 has both. To
support older distros too, build on an older baseline with static codec
archives and lower the floor.

The current Debian 13 build's other dynamic symbol floors are
`GLIBCXX_3.4.21`, `CXXABI_1.3.9` and `GOMP_4.5`, and its highest `GLIBC_*`
requirement is `GLIBC_2.38`. The package therefore also runs on other modern
glibc distributions with GTK 4 (for example Ubuntu 24.04 and newer), provided
they have the GTK4/GLib runtime libraries installed; it needs no LibRaw, lcms2
or libjpeg runtime packages.

### Licence obligations

LibRaw is dual-licensed CDDL-1.0 or LGPL-2.1-or-later. Release packages use
the CDDL-1.0 arm, which allows static linking without LGPL's relinking
requirement. Distributing a package therefore requires:

- shipping the LibRaw licence texts and notice (`licenses/LibRaw-LICENSE.CDDL`,
  `licenses/LibRaw-LICENSE.LGPL`, `THIRD-PARTY-NOTICES.md`);
- making LibRaw's source available: it is used unmodified from the build
  machine's distribution, whose version `THIRD-PARTY-NOTICES.md` records, and
  the notice says where to obtain it;
- shipping the lcms2 (MIT) and libjpeg-turbo (IJG/BSD/zlib, with the IJG
  acknowledgement) notices.

The texts live in `assets/licenses/` and `assets/THIRD-PARTY-NOTICES.md`;
packaging appends the linked LibRaw version and distribution package versions.

## Releases

Every push to `main` runs `.github/workflows/release.yml`. It verifies the tree,
computes the next `v0.X` tag from existing `v0.*` tags, builds the desktop
package inside a pinned Debian 13 container (glibc 2.41 and static codec
archives), checks with `readelf` that it needs no shared LibRaw, lcms2 or
libjpeg and no `GLIBC_*` symbol newer than the job's `GLIBC_FLOOR` (2.41),
checks that all shared libraries resolve and that the licence files are
present, and publishes it as a GitHub pre-release with the tar.gz attached.
Pushes to other branches do not publish releases; re-running the workflow for an
already released commit is a no-op.

## Configuration

Preferences (columns, widths, sort, preview panel) are edited in the app's
Preferences window and live at
`$XDG_CONFIG_HOME/photo-explorer/preferences.json` (or
`$HOME/.config/photo-explorer/preferences.json` when `XDG_CONFIG_HOME` is
unset). `StartFolder` defaults to the user's home Folder and can be overridden
on launch with `-folder`.

## Testing seams

- Core listing is driven through a fake `core.FileSystem`, asserting the visible
  **Entries** (order, Name, Type and human-readable Size).
- Core metadata is driven through fake `core.MetadataReader` values, asserting
  canonical fields, **Folder** classification, non-modal status, bounded and
  cancellable workers, and the in-memory cache.
- The metadata adapter is driven from a checked-in EXIF/RAW fixture corpus,
  asserting canonical values, EXIF-first precedence, embedded-preview EXIF
  being ignored, and graceful failures.
- Core navigation is driven through the same fake, asserting breadcrumbs,
  Back/Forward/Up history, folder-tree children, cancellation of a blocked
  listing on navigation away, and discarding stale listings.
- The local adapter is driven from the checked-in
  `internal/adapters/localfs/testdata/fixture` directory, including a Photo-like
  extension and a nested **Folder**.
- The XDG adapter is tested with an isolated `XDG_CONFIG_HOME`.
- The preview adapter is tested with a checked-in CC0 CR3 and ordinary JPEG,
  PNG, WebP and GIF fixtures. RAW tests assert half-size dimensions, camera
  WB/matrix/sRGB options, all nine RAW extensions, failing development and the
  focused **Photo**'s Develop action. The other eight RAW formats are routed
  to LibRaw but only CR3 decoding is verified by a checked-in fixture.
- EXIF Orientation of previews is tested with tag-modified copies built at
  test time (JPEG and TIFF-based RAW for values 1–8, the CR3 with a patched
  CMT1 tag). The gitignored `test-data/*.CR2` camera files add a local check
  and are skipped when missing.

- The GTK4 UI has unit tests for its pure helpers and the GIO `FileSystem`
  adapter (`internal/gtkui`); widget behaviour is checked against the live
  window by `photo-explorer -smoke` and by `docs/MANUAL-CHECKS.md`.

## Notes for later tickets

- `core.Explorer.ListFolder(ctx, folder)` returns `[]core.Entry` in the default
  order (Folders first, then case-insensitive Name).
- `core.Explorer.Open/Navigate/Back/Forward/Up` list the selected **Folder**,
  maintain history and cancel the previous Folder's listing. `Open` starts
  without history; the others add a history entry. A superseded listing returns
  `context.Canceled`.
- `core.Explorer.Breadcrumbs()` returns `[]core.Breadcrumb{Name, Path}`;
  `ChildFolders(ctx, folder)` returns `[]core.FolderNode{Name, Path}` for the
  tree. `CanBack/CanForward/CanUp` drive the disabled button states.
- `core.FileSystem` currently exposes `List`; add operations there rather than
  calling `os` from core or UI.
- `core.NewExplorerWithMetadata(files, reader, workers)` wires
  `core.MetadataReader`; `core.Entry.Metadata` holds all fifteen canonical
  fields and `core.Entry.IsPhotoFolder` records classification.
- `core.Metadata.FieldText(core.MetadataField)` renders a field for display;
  Exposure Time is held in seconds and shown as a fraction.
- `core.Explorer.Status()` is the non-modal metadata status message.
- `metadata.New(metadata.WithRawFallback(reader))` supplies LibRaw-normalised
  values; the default pure-Go TIFF subset is not a LibRaw decoder.
- `core.Configuration.Load/Save` uses `core.Preferences{StartFolder}` plus the
  preview panel's open state, width and per-profile field lists.
- `core.Previewer.Render(ctx, core.PreviewRequest{File, Mode})` produces encoded
  JPEG previews. `core.PreviewEmbedded` is the default; the Develop RAW action
  requests `core.PreviewDeveloped`. `core.PreviewPanel.Focus(ctx, entry,
  photoFolder)` and `core.PreviewPanel.Develop(ctx)` return `core.PreviewView`
  snapshots with `Image`, `Fields`, `Mode`, `Placeholder` and non-modal `Status`.
- `preview.New(preview.WithDeveloper(raw.New()))` wires the real LibRaw
  developer; `preview.ErrDevelopmentUnavailable` is reported by the `ci` and
  non-cgo builds. `raw.Options` and `raw.WithOptions` expose the development
  settings for adapter tests.
- Folder Size is the filesystem's stat size for now; background total-size
  calculation is a later ticket.
