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

	// One Configuration adapter serves both the start Folder and the detail
	// profiles, widths and sort restored into core on startup. Four background
	// readers keep the UI responsive on large Folders.
	explorer, err := core.NewExplorerWithOptions(ctx, localfs.New(), core.ExplorerOptions{
		Configuration:   config.NewXDG(),
		MetadataReader:  metadata.New(),
		MetadataWorkers: 4,
	})
	if err != nil {
		log.Fatalf("configure explorer: %v", err)
	}
	folder := explorer.Preferences().StartFolder
	if *startFolder != "" {
		folder = *startFolder
	}

	shell, err := ui.NewShell(ctx, explorer, folder)
	if err != nil {
		log.Fatalf("open start Folder %q: %v", folder, err)
	}

	application := newApp()
	window := application.NewWindow("Photo Explorer — " + folder)
	window.SetContent(shell.CanvasObject())
	window.Resize(fyne.NewSize(900, 600))
	run(application, window, shell.Entries(), shell.Status())
}
