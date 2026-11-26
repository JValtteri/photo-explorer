package ui

import (
	"context"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type previewConfig struct{ prefs core.Preferences }

func (c *previewConfig) Load(context.Context) (core.Preferences, error) { return c.prefs, nil }
func (c *previewConfig) Save(_ context.Context, prefs core.Preferences) error {
	c.prefs = prefs
	return nil
}

func TestPreviewSplitPersistsDraggedWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	ctx := context.Background()
	config := &previewConfig{prefs: core.DefaultPreferences("")}
	panel := core.NewPreviewPanel(nil, config)
	if err := panel.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}
	shell := &Shell{ctx: ctx, panel: panel}
	leading, trailing := widget.NewLabel("leading"), widget.NewLabel("trailing")
	split := newTrackingSplit(shell, leading, trailing)
	shell.previewSplit = split
	split.Resize(fyne.NewSize(900, 600))

	before := panel.Width()
	// A divider drag calls Split.SetOffset, which must be persisted as a
	// pixel width rather than only recording a collapsed/expanded flag.
	split.SetOffset(0.7)
	if got := config.prefs.PreviewWidth; got == before {
		t.Errorf("dragged width was not persisted: got %v, was %v", got, before)
	}
	dragged := config.prefs.PreviewWidth

	// Programmatic collapse already derives its offset from the stored width
	// and must not overwrite it with a zero-width trailing panel.
	trailing.Hide()
	split.setLayout(leading, trailing, 1)
	if got := config.prefs.PreviewWidth; got != dragged {
		t.Errorf("collapse changed stored width: got %v, want %v", got, dragged)
	}
}
