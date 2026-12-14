# 38: Quiet the log — tree permission errors and GTK slider warnings

**What the user saw:** A run logs `tree: list /root: ... Permission denied` for every unreadable folder under `/` (including `/tmp/systemd-private-*`), plus many `GtkGizmo (slider) reported min height -2` warnings.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] Expanding a folder the user can't read doesn't log anything. The tree row loses its expander, or shows that the folder can't be opened, quietly.
- [ ] Find out what causes the slider warnings: likely a scrollbar or Paned sized below zero, or app CSS. Fix it if it comes from our code. If it is the theme's or GTK's, write that here and leave it.
- [ ] Other real errors still log.

## Comments
