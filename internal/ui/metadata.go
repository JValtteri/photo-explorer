package ui

import (
	"slices"

	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// applyMetadata brings the shown Entries up to date with Photo metadata that
// core read in the background. Rows are updated in place: the selection,
// anchor and focused row follow their Entries by Path when a Metadata Field
// sort moves them, and the scroll position is left alone unless the focused
// row moved. It must run on the Fyne thread. changed lists the Paths core
// reported as changed; nil means "check everything".
func (s *Shell) applyMetadata(changed []string) {
	latest := s.explorer.Entries()
	if !samePaths(latest, s.entries) {
		// A newer listing is on its way through applyEntries.
		return
	}
	pathAt := func(row int) string {
		if row < 0 || row >= len(s.entries) {
			return ""
		}
		return s.entries[row].Path
	}
	selected := s.selectedPaths()
	anchor, focused := pathAt(s.anchorRow), pathAt(s.table.selectedRow)

	s.entries = latest
	rows := make(map[string]int, len(latest))
	for row, entry := range latest {
		rows[entry.Path] = row
	}
	s.selectedRows = make(map[int]bool, len(selected))
	for _, p := range selected {
		s.selectedRows[rows[p]] = true
	}
	if anchor != "" {
		s.anchorRow = rows[anchor]
	}
	if focused != "" && rows[focused] != s.table.selectedRow {
		s.moveFocusedRow(rows[focused])
	}

	s.status.SetText(s.explorer.Status())
	if !slices.Equal(s.fields, s.explorer.VisibleFields()) {
		s.refreshColumns() // the Folder became a Photo Folder
	}
	s.table.Refresh()

	if changed == nil || slices.ContainsFunc(selected, func(p string) bool { return slices.Contains(changed, p) }) {
		if entries := s.selectedEntries(); len(entries) > 0 {
			s.focusSelection(entries, s.photoFolderFor(entries[0]))
		}
	}
}

// moveFocusedRow moves Fyne's own selected cell without running the
// selection callbacks, which would otherwise reset the multi-selection and
// clear the preview.
func (s *Shell) moveFocusedRow(row int) {
	onSelected, onUnselected := s.table.OnSelected, s.table.OnUnselected
	s.table.OnSelected, s.table.OnUnselected = nil, nil
	s.table.Select(widget.TableCellID{Row: row, Col: s.table.selectedCol})
	s.table.OnSelected, s.table.OnUnselected = onSelected, onUnselected
	s.table.selectedRow = row
}

// samePaths reports whether two listings hold the same Entries, in any order.
func samePaths(a, b []core.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	paths := make(map[string]bool, len(a))
	for _, entry := range a {
		paths[entry.Path] = true
	}
	for _, entry := range b {
		if !paths[entry.Path] {
			return false
		}
	}
	return true
}
