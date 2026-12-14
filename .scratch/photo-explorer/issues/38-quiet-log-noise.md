# 38: Quiet the log — tree permission errors and GTK slider warnings

**What the user saw:** A run logs `tree: list /root: ... Permission denied` for every unreadable folder under `/` (including `/tmp/systemd-private-*`), plus many `GtkGizmo (slider) reported min height -2` warnings.

**Blocked by:** 33

**Status:** done

- [x] Expanding a folder the user can't read doesn't log anything. The tree row loses its expander, or shows that the folder can't be opened, quietly.
- [x] Find out what causes the slider warnings: likely a scrollbar or Paned sized below zero, or app CSS. Fix it if it comes from our code. If it is the theme's or GTK's, write that here and leave it.
- [x] Other real errors still log.

## Comments

**Agent (done):** Tree: a listing that fails with G_IO_ERROR_PERMISSION_DENIED (`isPermissionDenied` in giofs.go) is no longer logged; the row already counts a failed listing as empty, so it just loses its expander. Every other listing error still logs `tree: list ...`. Test: `TestGioFSListPermissionDenied` (a mode-000 Folder is recognised, a missing Folder is not). The smoke run (which expands `/`) now prints no `tree: list` lines.

Slider warnings come from the Breeze GTK4 theme, not our code: `/usr/share/themes/Breeze-Dark/gtk-4.0/gtk.css` gives `scrollbar slider` `min-width: 6px` (horizontal: `min-height: 6px`), `border: 5px` and `margin: -9px`, so 6 + 2*5 - 2*9 = -2, which GTK reports for every scrollbar. A smoke run with `GTK_THEME=Adwaita:dark` logs 0 slider warnings; with `GTK_THEME=Breeze-Dark` it logs 18. Our app CSS has no scrollbar rules. Left as is.
