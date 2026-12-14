# 21: GTK4 UI — window shell, navigation, icons and status bar

**What to build:** Turn the prototype's single list into a proper file-explorer window: toolbar with Back/Forward/Up, a breadcrumb bar, file-type icons, double-click to open, and the status bar.

**Blocked by:** 17: gotk4 UI prototype.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Split `main.go` into focused files (window/shell, detail view, drag-and-drop, clipboard, status) so later tickets can add features without a 2,000-line file.
- [ ] Header/toolbar with Back, Forward and Up (enabled per `CanBack/CanForward/CanUp`), plus Alt+Left/Alt+Right/Alt+Up and Backspace shortcuts.
- [ ] A clickable breadcrumb bar from `Breadcrumbs()` replaces the always-visible location `gtk.Entry`. Ctrl+L (or clicking empty breadcrumb space) switches to an editable location field for typed paths/URIs, and Escape returns to breadcrumbs. This removes the stray `gtk_drop_target_async` criticals during drags.
- [x] Name column shows a themed icon per Entry from GIO content types (`g_content_type_guess` by name → `g_content_type_get_icon`), folder icon for Folders; it follows the desktop icon theme (Breeze on KDE).
- [ ] Double-click/Enter on a Folder navigates; on a File opens it with the default application (`gtk_file_launcher_launch` or `g_app_info_launch_default_for_uri`).
- [x] Status bar shows `StatusSummary()` via `OnStatusChanged` (selection count and size, Folder count and size, "calculating…"/"—"), updated on the GTK main thread.
- [x] Rows have sensible height and padding; investigate the user's report that the top pixels of text look clipped (KDE Plasma Wayland) and fix it if the cause is in our CSS/layout, otherwise note findings.

## Comments

- Implemented in `prototypes/gotk4/`: split into main/shell/detail/dnd/clipboard/status/icons.go; icon toolbar (Back/Forward/Up sensitivity from core), breadcrumb bar in a `GtkStack` with the location `GtkEntry` (Ctrl+L or click on empty crumb space; Escape, Enter or focus-out returns), window-wide shortcuts in the bubble phase so the field keeps its own keys, themed icons via `g_content_type_guess` (by Name) + `g_content_type_get_icon`, activation launches Files with `GtkFileLauncher`, status bar shows `StatusSummary()` re-read on the main loop after each `OnStatusChanged`, and selection is pushed to core with `SetSelection`. Backspace kept as Up, as before.
- Verified: `go test` (new `crumbLabels` and content-type/icon tests) and `-smoke`, extended with icons, location bar toggle, status bar text and Folder activation + Back/Forward/Up with button sensitivity and breadcrumbs. Unticked boxes need the hands-on steps 12–15 in MANUAL-CHECKS.md (real key presses, clicks, launching a File).
- Text clipping: not our layout. The old cells had no padding at all under Breeze (now 3px/6px), but the faint/cut top stroke of T, F, E, B remains with padding. It comes from GTK 4.18's GPU renderer (GL and Vulkan) at KWin's fractional scale 1.15; `GSK_RENDERER=cairo` renders the same text crisply, and `gtk-font-rendering=manual` with hinting did not change it. Options for later: leave it, or offer the Cairo renderer as a setting.
- Breeze's GTK4 scrollbars log `GtkGizmo (slider) reported min width -2` warnings; the breadcrumb scroller adds two more. Harmless theme issue.
