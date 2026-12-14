# 27: GTK4 UI — polish and parity review against the Fyne UI

**What to build:** Make the GTK4 UI feel finished and check it against the spec's user stories and the Fyne UI, so the user can decide on replacing it.

**Blocked by:** 22, 23, 24, 25, 26.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [ ] Keyboard navigation and focus order are sensible (Tab between tree, list, preview; type-ahead find in the list).
- [ ] Window size and pane state persist; app icon and window title set; looks right with Breeze (KDE) and Adwaita themes and in dark mode.
- [ ] A parity table in this ticket's Comments maps spec user stories 1–80 to GTK4 UI: done / missing / differs, with a short note per gap.
- [ ] `MANUAL-CHECKS.md` covers every feature for a final hands-on review.

## Comments

- Review notes to fold in: (1) preview-panel status messages (e.g. "unsupported Photo preview") overwrite an operation's success message right after it (found in ticket 25); (2) a superseded navigation shows "open: context canceled" in the status bar — drop `context.Canceled` silently; (3) offer `GSK_RENDERER=cairo` as the default when unset (fixes clipped text tops at fractional scale, ticket 21) — confirm with the user first; (4) changing preview fields in Preferences re-develops a developed RAW — refresh only the field list (ticket 26); (5) prototype `go vet` warns "possible misuse of unsafe.Pointer" at giofs.go:326 — fix it so `go vet` is clean.
