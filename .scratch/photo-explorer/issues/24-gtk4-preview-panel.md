# 24: GTK4 UI — preview panel with Develop RAW and Pile preview

**What to build:** The collapsible right-hand preview panel: embedded preview for one Photo, Develop RAW, Pile preview for multi-selection, and the per-profile preview field list with "multiple selected" aggregation.

**Blocked by:** 21.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita so it fits KDE/Breeze as well as GNOME). Drive `internal/core` and the existing adapters (`internal/adapters/{metadata,preview,preview/raw,config}`) unchanged; the Fyne UI in `internal/ui` is the behaviour reference. Keep `prototypes/gotk4/MANUAL-CHECKS.md` current.

- [x] Right pane in a `GtkPaned`, driven by `core.PreviewPanel` with the preview adapter (and `raw` developer when built with LibRaw); collapse/restore via toolbar button and F11 or similar; open state and width persisted.
- [x] Single Photo: scaled preview (`GtkPicture`, content-fit contain) plus a placeholder for unsupported/corrupt Files; loading never blocks the UI and stale results are dropped on navigation.
- [x] "Develop RAW" button for RAW Photos; failure keeps the embedded preview and shows a status message.
- [x] Multi-selection shows the Pile preview (up to three decoded Photos, glyphs for the rest).
- [x] Field list below the image from the preview profile; "multiple selected" where values differ.

## Comments

**Agent (implementation):** Done in `prototypes/gotk4/preview.go`. One `core.PreviewPanel` lives for the session; a small `switchPreviewer` forwards to `preview.New(fs, preview.WithDeveloper(raw.New(fs)))` for the current GIO adapter, so a mount switch needs no new panel. The panel is the end child of a `GtkPaned` that keeps its width on window resize; the toolbar image button and F11 (Dolphin's key for its information panel) collapse it, and open state and width go through core (`SetOpen`, debounced `SetWidth`). JPEGs are decoded into `GdkTexture`s on core's worker goroutine, and a result is dropped on the main loop unless it still matches core's `View()`. A collapsed panel does no preview work. No field chooser for the preview profile yet (not in this ticket; the Fyne "Configure fields" belongs with ticket 26). Found and fixed a prototype bug on the way: `gioReader.Read` handed callers' slices straight to C, and cgo panicked when `image/jpeg` read into its decoder buffer; it now reads through its own buffer. `-smoke` covers stored width, stale-render dropping, image + fields (upright `portrait.CR2`), Develop RAW, placeholder, Pile with "multiple selected", collapse/restore and width saving; it passes on `test-data/` and on `~`. Manual checks 25–29 in `MANUAL-CHECKS.md` remain.
