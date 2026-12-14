# 33: GTK4 UI becomes the app's UI (move into the main module)

**What to do:** The user has accepted the GTK4 prototype as the real UI. Move `prototypes/gotk4/` into the main module so `cmd/photo-explorer` launches the GTK4 window. The Fyne UI stays in the tree for now; ticket 34 deletes it.

**Blocked by:** none.

**Status:** done

- [x] The GTK4 code lives in the main module, e.g. `internal/gtkui/`, using the root `go.mod`. `prototypes/gotk4/go.mod`, `go.sum`, the committed binary and the prototype folder are gone. The pkg-config shim moves to a sensible place, e.g. `build/pkgconfig/`.
- [x] `cmd/photo-explorer` starts the GTK4 UI. It keeps the existing `-folder` flag and the positional start folder, and `-smoke` still runs the automated live-window checks with a throwaway XDG_CONFIG_HOME.
- [x] Window state stays in its own file under the app's config folder, and the user's `preferences.json` is untouched.
- [x] `MANUAL-CHECKS.md` moves to `docs/` with its paths and build commands updated.
- [x] Root `go build ./...`, `go vet ./...` and `go test ./...` pass. `go test -tags ci ./...` still passes, or the core and adapter packages are tested under `-tags ci` with the reason written down here.
- [x] A smoke run prints SMOKE PASS.

## Comments

- Done. `prototypes/gotk4/*.go` and the icon moved to `internal/gtkui/` (package `gtkui`; `main.go` became `app.go` with `Run(Options{Start, Smoke}) int`), using the root `go.mod` (gotk4 v0.3.1 added; `golang.org/x/sync` now v0.11.0). The pkg-config shim is in `build/pkgconfig/`; the prototype's go.mod/go.sum/.gitignore, local binary and folder are gone. `cmd/photo-explorer` launches GTK4 with `-folder`, the positional start folder (`-folder` wins) and `-smoke`; with neither, it opens the saved StartFolder (as the Fyne app did), else home. The Fyne `main`, its build-tag driver files and `startup_test.go` moved to `cmd/photo-explorer-fyne/` so ticket 34 can delete them together with `internal/ui`; `scripts/package.sh` points there for now. README and `docs/MANUAL-CHECKS.md` updated.
- Window state stays in `~/.config/photo-explorer/gtk4-window.json`; smoke runs use a temporary XDG_CONFIG_HOME/XDG_CACHE_HOME. Checked: the user's `preferences.json` and `gtk4-window.json` hashes were unchanged after two smoke runs.
- `go build/vet/test ./...` and `go test -tags ci ./...` pass. Note: every root build now needs `libgtk-4-dev` and `PKG_CONFIG_PATH=$PWD/build/pkgconfig` (or `libgirepository1.0-dev`), including `-tags ci`, which still only stubs LibRaw. The release workflow does not install GTK yet, so CI on main fails until ticket 35.
- Smoke (`-smoke -folder <tmp>` and `-smoke <tmp>`, throwaway folders) printed SMOKE PASS.
- Left for ticket 35: the GTK application ID is still `io.github.jvaltteri.PhotoExplorerGtkProto`, and the .desktop entry does not match it.
