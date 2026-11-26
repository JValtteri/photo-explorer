# 09: Pile preview and multi-selection aggregation

**What to build:** Preview behaviour for more than one selected Entry, including a visual pile and aggregated Metadata Field display in the preview panel only.

**Blocked by:** 07: Preview a single Photo.

**Status:** ready-for-agent

- [ ] Selecting several Entries shows a Pile preview instead of a single Photo preview.
- [ ] Up to three Photos in the selection are decoded into the pile; any remaining Entries are shown as glyphs.
- [ ] A mixed selection combines Photo glyphs and Non-photo file glyphs according to what is selected.
- [ ] The preview panel shows "multiple selected" for a Metadata Field whose values differ across the selection, and shows the shared value when all selected Entries have the same value.
- [ ] "multiple selected" appears only in the preview panel; the detail list continues to show each Entry's own values.
- [ ] Pile composition and aggregation rules are tested at the core seam with fake adapters, including mixed and empty-value cases.
