# 35: Package and release the GTK4 UI (user story 80)

**What to do:** Update `scripts/package.sh` and `.github/workflows/release.yml` for the GTK4 UI. The tar.gz keeps the binary, the .desktop entry, the icon (`photo-explorer.png`) and the third-party notices. GTK4 links dynamically; LibRaw stays static as today.

**Blocked by:** 34

**Status:** ready-for-agent

- [ ] `package.sh` drops the Fyne build tags and modes and builds the GTK4 binary.
- [ ] The .desktop entry's `StartupWMClass` (or the app ID) matches the GTK application ID, so Wayland shows the icon.
- [ ] The release workflow installs `libgtk-4-dev` instead of the Fyne/GL/X11 packages, then runs `go test ./...` and `go vet ./...`.
- [ ] The notices name GTK4/GLib (LGPL, dynamically linked) and gotk4.
- [ ] A local `scripts/package.sh` run produces a tar.gz, and the extracted binary starts. Don't push.

## Comments
- From ticket 33: the GTK application ID is still `io.github.jvaltteri.PhotoExplorerGtkProto`. Rename it to the real app ID, and make the .desktop file name and `StartupWMClass` match it. Root builds now need `PKG_CONFIG_PATH=$PWD/build/pkgconfig` (the gobject-introspection shim) and libgtk-4-dev, so CI fails until this ticket lands.
