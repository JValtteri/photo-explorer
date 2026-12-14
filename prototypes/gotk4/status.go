package main

import (
	"log"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// buildStatusBar: the last action or error on the left, core's
// StatusSummary (selection or Folder count and size) on the right.
func (a *app) buildStatusBar() gtk.Widgetter {
	a.message = gtk.NewLabel("")
	a.message.SetXAlign(0)
	a.message.SetHExpand(true)
	a.message.SetEllipsize(3) // PANGO_ELLIPSIZE_END
	a.summary = gtk.NewLabel("")
	a.summary.SetXAlign(1)
	bar := gtk.NewBox(gtk.OrientationHorizontal, 12)
	bar.SetMarginTop(3)
	bar.SetMarginBottom(3)
	bar.SetMarginStart(8)
	bar.SetMarginEnd(8)
	bar.Append(a.message)
	bar.Append(a.summary)
	return bar
}

// watchStatus subscribes to the current Explorer's status changes. Core
// calls listeners from its worker goroutines, so the label update hops to
// the GTK main loop and re-reads the summary there; snapshots arriving out
// of order cannot then leave a stale text behind.
func (a *app) watchStatus() {
	if a.unsubscribe != nil {
		a.unsubscribe()
	}
	explorer := a.explorer
	a.unsubscribe = explorer.OnStatusChanged(func(core.StatusBar) {
		glib.IdleAdd(func() {
			if explorer == a.explorer {
				a.refreshSummary()
			}
		})
	})
}

func (a *app) refreshSummary() {
	a.summary.SetText(a.explorer.StatusSummary().Text)
}

func (a *app) setStatus(s string) {
	a.message.SetText(s)
	if s != "" {
		log.Print("status: ", s)
	}
}
