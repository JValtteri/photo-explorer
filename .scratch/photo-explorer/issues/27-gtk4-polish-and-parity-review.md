# 27: GTK4 UI — polish and parity review against the Fyne UI

**What to build:** Make the GTK4 UI feel finished and check it against the spec's user stories and the Fyne UI, so the user can decide on replacing it.

**Blocked by:** 22, 23, 24, 25, 26.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Keyboard navigation and focus order are sensible (Tab between tree, list, preview; type-ahead find in the list).
- [x] Window size and pane state persist; app icon and window title set; looks right with Breeze (KDE) and Adwaita themes and in dark mode.
- [ ] (moved to ticket 30) A parity table in this ticket's Comments maps spec user stories 1–80 to GTK4 UI: done / missing / differs, with a short note per gap.
- [ ] (moved to ticket 30) `MANUAL-CHECKS.md` covers every feature for a final hands-on review.

## Comments

- Review notes to fold in: (1) preview-panel status messages (e.g. "unsupported Photo preview") overwrite an operation's success message right after it (found in ticket 25); (2) a superseded navigation shows "open: context canceled" in the status bar — drop `context.Canceled` silently; (3) offer `GSK_RENDERER=cairo` as the default when unset (fixes clipped text tops at fractional scale, ticket 21) — confirm with the user first; (4) changing preview fields in Preferences re-develops a developed RAW — refresh only the field list (ticket 26); (5) prototype `go vet` warns "possible misuse of unsafe.Pointer" at giofs.go:326 — fix it so `go vet` is clean.
- Agent (2026-12-14): Polish and review notes done; the parity table and the final checklist review are split into ticket 30. Keyboard (`focus.go`): Tab/Shift+Tab cycle tree → list → preview in the capture phase, skipping hidden panes (popovers and the location field keep their own Tab); type-ahead find in the list (case-insensitive prefix, 1 s reset, a repeated letter steps through matches). Window state (`winstate.go`): size, maximized, tree visibility and width saved on close to `~/.config/photo-explorer/gtk4-window.json` (core's Preferences have no window or tree state, so this stays prototype-local; noted for the parity table); preview state was already persisted through core. App icon `assets/icon.png` (copied as `prototypes/gotk4/photo-explorer.png`, embedded, put on the icon theme search path from the user cache dir) and title `<location> — Photo Explorer`; on Wayland the compositor needs a desktop file for the app ID, so the icon may stay generic there. Review notes: (1) preview status stays in the panel's own label, no longer copied to the status bar (as Fyne); (2) `context.Canceled` from a superseded navigation is dropped (`reportError`); (3) `GSK_RENDERER=cairo` default **not changed**, still an open decision for the user (MANUAL-CHECKS 16); (4) a preview field edit on a single Entry rebuilds only the field list from the Entry's Metadata (no render, a developed RAW stays developed; a Pile is still re-rendered; core has no fields-only refresh); (5) `go vet` clean (the GFile pointer is now converted in C). `-smoke` extended (`smoke_polish.go`) and passes on `test-data` and on a Regular Folder under `GTK_THEME=Adwaita:dark`; new unit tests in `polish_test.go`. Theme appearance (Breeze, Adwaita, dark) needs the hands-on MANUAL-CHECKS 36–39.
