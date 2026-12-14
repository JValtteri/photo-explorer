//go:build !fyne

package main

import (
	"context"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func init() {
	// fyne/test installs a dummy app during package init. Clear it so the
	// headless binary starts like the desktop binary: no current app until
	// newApp is called. Startup smoke tests then catch ordering regressions.
	fyne.SetCurrentApp(nil)
}

// newApp uses Fyne's software driver so builds and smoke tests work on hosts
// without GL/X11 development libraries. It shows no desktop window.
func newApp() fyne.App {
	return test.NewApp()
}

func run(application fyne.App, _ fyne.Window, explorer *core.Explorer) {
	// Photo metadata arrives in the background; the smoke output shows the
	// listing once it has settled.
	if err := explorer.WaitForMetadata(context.Background()); err != nil {
		fmt.Printf("wait for metadata: %v\n", err)
	}
	entries, status := explorer.Entries(), explorer.Status()
	fmt.Println("Photo Explorer headless smoke test:")
	for _, entry := range entries {
		fmt.Printf("%s\t%s\t%s\t%s\n", entry.Name, entry.Type, entry.SizeText, entry.Metadata.FieldText(core.DateTakenField))
	}
	if status != "" {
		fmt.Printf("status: %s\n", status)
	}
	if len(entries) > 1 {
		// A nil Previewer exercises the headless fallback: every selected
		// Entry becomes a glyph and the status stays non-modal.
		view := core.NewPreviewPanel(nil, nil).FocusSelection(context.Background(), entries, false)
		fmt.Printf("pile preview: %d tiles, status %q\n", len(view.Pile.Tiles), view.Status)
	}
	application.Quit()
}
