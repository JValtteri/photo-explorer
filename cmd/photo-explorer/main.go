// Command photo-explorer launches the single-window detail view.
package main

import (
	"context"
	"flag"
	"log"

	"fyne.io/fyne/v2"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
	"github.com/jvaltteri/photo-explorer/internal/core"
	"github.com/jvaltteri/photo-explorer/internal/ui"
)

func main() {
	startFolder := flag.String("folder", "", "start Folder (overrides the saved preference)")
	flag.Parse()

	ctx := context.Background()
	prefs, err := config.NewXDG().Load(ctx)
	if err != nil {
		log.Fatalf("load preferences: %v", err)
	}
	folder := prefs.StartFolder
	if *startFolder != "" {
		folder = *startFolder
	}

	// Four background readers keep the UI responsive on large Folders; the
	// loader cancels outstanding work when ctx is cancelled on navigation.
	explorer := core.NewExplorerWithMetadata(localfs.New(), metadata.New(), 4)
	shell, err := ui.NewShell(ctx, explorer, folder)
	if err != nil {
		log.Fatalf("open start Folder %q: %v", folder, err)
	}

	application := newApp()
	window := application.NewWindow("Photo Explorer — " + folder)
	window.SetContent(shell.CanvasObject())
	shell.AttachWindow(window)
	window.Resize(fyne.NewSize(900, 600))
	run(application, window, shell.Entries(), shell.Status())
}
