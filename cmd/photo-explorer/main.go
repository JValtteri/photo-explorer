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
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview/raw"
	"github.com/jvaltteri/photo-explorer/internal/core"
	"github.com/jvaltteri/photo-explorer/internal/ui"
)

func main() {
	startFolder := flag.String("folder", "", "start Folder (overrides the saved preference)")
	flag.Parse()

	// Fyne widgets need a current app before any renderer is created. NewShell
	// builds widgets that force renderer creation while sizing them.
	application := newApp()

	ctx := context.Background()

	// One Configuration adapter serves the start Folder, detail profiles,
	// widths, sort and preview panel state. Four background readers keep the
	// UI responsive on large Folders.
	configStore := config.NewXDG()
	files := localfs.New()
	explorer, err := core.NewExplorer(ctx, files,
		core.WithConfiguration(configStore),
		core.WithMetadataReader(metadata.New(files)),
		core.WithMetadataWorkers(4),
	)
	if err != nil {
		log.Fatalf("configure explorer: %v", err)
	}
	folder := explorer.Preferences().StartFolder
	if *startFolder != "" {
		folder = *startFolder
	}

	// Embedded JPEGs stay the default preview; the explicit Develop RAW action
	// reaches the LibRaw developer through preview.WithDeveloper.
	panel := core.NewPreviewPanel(preview.New(files, preview.WithDeveloper(raw.New(files))), configStore)
	shell, err := ui.NewShell(ctx, explorer, folder, ui.WithPreviewPanel(panel))
	if err != nil {
		log.Fatalf("open start Folder %q: %v", folder, err)
	}

	window := application.NewWindow("Photo Explorer — " + folder)
	window.SetContent(shell.CanvasObject())
	shell.AttachWindow(window)
	window.Resize(fyne.NewSize(900, 600))
	window.SetOnClosed(func() {
		if err := panel.Save(ctx); err != nil {
			log.Printf("save preview panel state: %v", err)
		}
	})
	run(application, window, shell.Entries(), shell.Status())
}
