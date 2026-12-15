# 35: Package and release the GTK4 UI (user story 80)

**What to do:** Update `scripts/package.sh` and `.github/workflows/release.yml` for the GTK4 UI. The tar.gz keeps the binary, the .desktop entry, the icon (`photo-explorer.png`) and the third-party notices. GTK4 links dynamically; LibRaw stays static as today.

**Blocked by:** 34

**Status:** done

- [x] `package.sh` drops the Fyne build tags and modes and builds the GTK4 binary.
- [x] The .desktop entry's `StartupWMClass` (or the app ID) matches the GTK application ID, so Wayland shows the icon.
- [x] The release workflow installs `libgtk-4-dev` instead of the Fyne/GL/X11 packages, then runs `go test ./...` and `go vet ./...`.
- [x] The notices name GTK4/GLib (LGPL, dynamically linked) and gotk4.
- [x] A local `scripts/package.sh` run produces a tar.gz, and the extracted binary starts. Don't push.

## Comments
- From ticket 33: the GTK application ID is still `io.github.jvaltteri.PhotoExplorerGtkProto`. Rename it to the real app ID, and make the .desktop file name and `StartupWMClass` match it. Root builds now need `PKG_CONFIG_PATH=$PWD/build/pkgconfig` (the gobject-introspection shim) and libgtk-4-dev, so CI fails until this ticket lands.
- Agent (2026-12-16): done. App ID is now `io.github.jvaltteri.PhotoExplorer` (`internal/gtkui/app.go`); the desktop entry is renamed to `assets/io.github.jvaltteri.PhotoExplorer.desktop` (file name matches the app ID, as Wayland needs for the icon) and carries `StartupWMClass=io.github.jvaltteri.PhotoExplorer`. `scripts/package.sh` stages it under that name and adds `build/pkgconfig` (the gobject-introspection shim) to `PKG_CONFIG_PATH` itself, so it needs no extra env. `.github/workflows/release.yml` installs `pkg-config libraw-dev liblcms2-dev libjpeg-dev libgtk-4-dev` instead of the Fyne/GL/X11 packages (the Fyne build tags/modes the ticket mentions were already gone with ticket 34 — nothing left to drop) and sets the shim on the Verify step; `go test ./...` and `go vet ./...` are unchanged. `assets/THIRD-PARTY-NOTICES.md` now names GTK4/GLib (LGPL-2.1-or-later, linked dynamically, not distributed) and gotk4 (the `gotk4/pkg` module, MPL-2.0 — note the upstream repo's root LICENSE.md covers only the AGPL `gir` part; the module we import is MPL-2.0). `README.md` and `docs/MANUAL-CHECKS.md` (steps 37, 44) updated to match.
  Verification on this machine: `go vet ./...` and `go test -count=1 ./...` pass; `./scripts/package.sh 0.1.0` produced `dist/photo-explorer-0.1.0.tar.gz` (11m21s, from-scratch gotk4 build via the script's private GOCACHE). The extracted binary links `libgtk-4.so.1`, glib/gio/gobject, pango, cairo, gdk-pixbuf and graphene dynamically and has **no** NEEDED entry for libraw, lcms2 or libjpeg (static as designed); `ldd` resolves everything. The extracted binary was run with `-smoke` against `test-data/` on the local X display: **SMOKE PASS**, exit 0. This machine has no libraw-dev/lcms2-dev; the static build used a prefix-fixed copy of a previous session's local sysroot (`/tmp/opencode/t35-pc`) — on CI, where `libraw-dev` etc. are installed system-wide, the script needs no extra environment.
  Left for a human: the gotk4 MPL-2.0 text is referenced, not shipped under `licenses/` (the notice points upstream); and the archive's `icon.png` still needs installing into the user's icon theme for the desktop entry's `Icon=photo-explorer` to resolve — an install-script concern, out of this ticket's scope. Nothing pushed.
