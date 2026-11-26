package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

// trackingSplit is the preview panel's horizontal Split. Fyne's divider changes
// the embedded Split offset on every drag; Refresh observes that change so the
// new pixel width can be persisted, not just the collapsed state.
type trackingSplit struct {
	*container.Split

	shell           *Shell
	renderer        fyne.WidgetRenderer
	lastOffset      float64
	suppressPersist bool
}

func newTrackingSplit(shell *Shell, leading, trailing fyne.CanvasObject) *trackingSplit {
	base := container.NewHSplit(leading, trailing)
	split := &trackingSplit{
		Split:      base,
		shell:      shell,
		lastOffset: base.Offset,
	}
	// Extending the Split routes its Refresh through this type while keeping
	// Fyne's own divider and renderer for layout and hit testing.
	base.ExtendBaseWidget(split)
	split.renderer = base.CreateRenderer()
	return split
}

// CreateRenderer returns the renderer built from the embedded Split. Fyne's
// renderer talks to the embedded Split directly, so this does not recurse.
func (s *trackingSplit) CreateRenderer() fyne.WidgetRenderer { return s.renderer }

// Refresh persists a drag/resize-derived width before delegating layout to
// Fyne. Programmatic layout changes set suppressPersist because their offset
// already comes from the stored width.
func (s *trackingSplit) Refresh() {
	if !s.suppressPersist && s.Split.Offset != s.lastOffset {
		s.lastOffset = s.Split.Offset
		if s.Split.Trailing != nil {
			s.shell.storePreviewWidthFromOffset(s.Split.Offset)
		}
	}
	s.renderer.Refresh()
}

// setLayout applies a precomputed layout without treating it as a user drag.
func (s *trackingSplit) setLayout(leading, trailing fyne.CanvasObject, offset float64) {
	s.suppressPersist = true
	s.Split.Leading = leading
	s.Split.Trailing = trailing
	s.Split.Offset = offset
	s.Refresh()
	s.suppressPersist = false
}
