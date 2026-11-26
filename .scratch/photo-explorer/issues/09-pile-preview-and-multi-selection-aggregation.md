# 09: Pile preview and multi-selection aggregation

**What to build:** Preview behaviour for more than one selected Entry, including a visual pile and aggregated Metadata Field display in the preview panel only.

**Blocked by:** 07: Preview a single Photo.

**Status:** resolved

- [x] Selecting several Entries shows a Pile preview instead of a single Photo preview.
- [x] Up to three Photos in the selection are decoded into the pile; any remaining Entries are shown as glyphs.
- [x] A mixed selection combines Photo glyphs and Non-photo file glyphs according to what is selected.
- [x] The preview panel shows "multiple selected" for a Metadata Field whose values differ across the selection, and shows the shared value when all selected Entries have the same value.
- [x] "multiple selected" appears only in the preview panel; the detail list continues to show each Entry's own values.
- [x] Pile composition and aggregation rules are tested at the core seam with fake adapters, including mixed and empty-value cases.

## Comments

- 2026-11-26: Implemented `core.PreviewPanel.FocusSelection`, `core.PilePreview` with at most three decoded Photos plus glyphs, and preview-only aggregation through `core.MultipleSelectedText`. The Fyne shell offers Ctrl-click and Select all for multi-selection; detail cells remain per-Entry. Core tests use fake Previewer, Configuration, FileSystem and MetadataReader adapters; headless smoke covers the nil-Previewer fallback.
