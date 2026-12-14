// Command photo-explorer launches the GTK4 Photo Explorer window.
package main

import (
	"flag"
	"os"

	"github.com/jvaltteri/photo-explorer/internal/gtkui"
)

func main() {
	folder := flag.String("folder", "", "start Folder or GVfs URI (overrides the positional argument)")
	smoke := flag.Bool("smoke", false, "run automated checks against the live window, then quit")
	flag.Parse()
	start := flag.Arg(0)
	if *folder != "" {
		start = *folder
	}
	os.Exit(gtkui.Run(gtkui.Options{Start: start, Smoke: *smoke}))
}
