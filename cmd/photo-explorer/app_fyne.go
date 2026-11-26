//go:build fyne

package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// newApp creates the real desktop driver. It requires Fyne's native GL and X11
// development libraries at build time.
func newApp() fyne.App {
	return app.NewWithID("dev.photoexplorer.PhotoExplorer")
}

func run(_ fyne.App, window fyne.Window, _ []core.Entry, _ string) {
	window.ShowAndRun()
}
