# 24: GTK4 UI — preview panel with Develop RAW and Pile preview

**What to build:** The collapsible right-hand preview panel: embedded preview for one Photo, Develop RAW, Pile preview for multi-selection, and the per-profile preview field list with "multiple selected" aggregation.

**Blocked by:** 21.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [ ] Right pane in a `GtkPaned`, driven by `core.PreviewPanel` with the preview adapter (and `raw` developer when built with LibRaw); collapse/restore via toolbar button and F11 or similar; open state and width persisted.
- [ ] Single Photo: scaled preview (`GtkPicture`, content-fit contain) plus a placeholder for unsupported/corrupt Files; loading never blocks the UI and stale results are dropped on navigation.
- [ ] "Develop RAW" button for RAW Photos; failure keeps the embedded preview and shows a status message.
- [ ] Multi-selection shows the Pile preview (up to three decoded Photos, glyphs for the rest).
- [ ] Field list below the image from the preview profile; "multiple selected" where values differ.
