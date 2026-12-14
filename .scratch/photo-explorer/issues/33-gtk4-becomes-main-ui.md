# 33: GTK4 UI becomes the app's UI (move into the main module)

**What to do:** The user has accepted the GTK4 prototype as the real UI. Move `prototypes/gotk4/` into the main module so `cmd/photo-explorer` launches the GTK4 window. The Fyne UI stays in the tree for now; ticket 34 deletes it.

**Blocked by:** none.

**Status:** ready-for-agent

- [ ] The GTK4 code lives in the main module, e.g. `internal/gtkui/`, using the root `go.mod`. `prototypes/gotk4/go.mod`, `go.sum`, the committed binary and the prototype folder are gone. The pkg-config shim moves to a sensible place, e.g. `build/pkgconfig/`.
- [ ] `cmd/photo-explorer` starts the GTK4 UI. It keeps the existing `-folder` flag and the positional start folder, and `-smoke` still runs the automated live-window checks with a throwaway XDG_CONFIG_HOME.
- [ ] Window state stays in its own file under the app's config folder, and the user's `preferences.json` is untouched.
- [ ] `MANUAL-CHECKS.md` moves to `docs/` with its paths and build commands updated.
- [ ] Root `go build ./...`, `go vet ./...` and `go test ./...` pass. `go test -tags ci ./...` still passes, or the core and adapter packages are tested under `-tags ci` with the reason written down here.
- [ ] A smoke run prints SMOKE PASS.

## Comments
