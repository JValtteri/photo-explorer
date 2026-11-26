//go:build !fyne

package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// newApp uses Fyne's software driver so builds and smoke tests work on hosts
// without GL/X11 development libraries. It shows no desktop window.
func newApp() fyne.App {
	return test.NewApp()
}

func run(application fyne.App, _ fyne.Window, entries []core.Entry, status string) {
	fmt.Println("Photo Explorer headless smoke test:")
	for _, entry := range entries {
		fmt.Printf("%s\t%s\t%s\t%s\n", entry.Name, entry.Type, entry.SizeText, entry.Metadata.FieldText(core.DateTakenField))
	}
	if status != "" {
		fmt.Printf("status: %s\n", status)
	}
	application.Quit()
}
