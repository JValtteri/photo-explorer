package gtkui

import (
	"log"
	"slices"
	"strings"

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
	a.message.SetSingleLineMode(true)
	// The label may shrink to nothing and ellipsize; a long message never
	// widens the window or grows the bar.
	a.message.SetWidthChars(1)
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

// watchStatus subscribes to the current Explorer's status and metadata
// changes. Core calls listeners from its worker goroutines, so updates hop
// to the GTK main loop and re-read core's state there; snapshots arriving
// out of order cannot then leave a stale text behind.
func (a *app) watchStatus() {
	if a.unsubscribe != nil {
		a.unsubscribe()
	}
	explorer := a.explorer
	stopStatus := explorer.OnStatusChanged(func(core.StatusBar) {
		glib.IdleAdd(func() {
			if explorer == a.explorer {
				a.refreshSummary()
			}
		})
	})
	// Photo metadata arrives after a listing is shown; apply it on the main
	// loop, where applyMetadata drops anything not for the shown listing.
	stopMetadata := explorer.OnMetadataChanged(func(update core.MetadataUpdate) {
		glib.IdleAdd(func() {
			if explorer == a.explorer {
				// Each failure is in exactly one update: log it once here,
				// while the status bar shows only core's summary.
				for _, problem := range update.Problems {
					log.Print("photo details: ", problem)
				}
				a.applyMetadata(update.Changed)
			}
		})
	})
	// Child Folder sizes arrive the same way and update the Size cells.
	stopSizes := explorer.OnFolderSizesChanged(func(update core.FolderSizesUpdate) {
		glib.IdleAdd(func() {
			if explorer == a.explorer {
				a.applyMetadata(update.Changed)
			}
		})
	})
	a.unsubscribe = func() { stopStatus(); stopMetadata(); stopSizes() }
}

func (a *app) refreshSummary() {
	a.summary.SetText(a.explorer.StatusSummary().Text)
}

// setStatus shows the last action or error. The text is folded onto one
// line, and is logged only when it changes.
func (a *app) setStatus(s string) {
	a.fileStatus = false
	a.metaStatus = ""
	a.showMessage(s)
}

// setFileStatus shows a message about the selected Entries or the shown
// Folder; it clears when the selection or the Folder changes.
func (a *app) setFileStatus(s string) {
	a.setStatus(s)
	a.fileStatus = s != ""
}

// showMetadataStatus shows core's photo-details summary for the listing on
// screen. With force unset it only shows a summary that changed, so a
// message cleared by a selection change stays cleared until there is news.
func (a *app) showMetadataStatus(force bool) {
	s := a.explorer.Status()
	if !force && s == a.metaStatus {
		return
	}
	a.setFileStatus(s)
	a.metaStatus = s
}

// selectionChanged clears a message about a file when the user selected
// other Entries. A model rebuilt with the same selection, as a metadata
// update or a refresh does, keeps it.
func (a *app) selectionChanged(paths []string) {
	paths = slices.Sorted(slices.Values(paths))
	if slices.Equal(paths, a.lastSelection) {
		return
	}
	a.lastSelection = paths
	a.clearFileStatus()
}

// clearFileStatus clears a message about a file once the selection or the
// Folder changed; other messages stay.
func (a *app) clearFileStatus() {
	if a.fileStatus {
		a.fileStatus = false
		a.showMessage("")
	}
}

func (a *app) showMessage(s string) {
	s = oneLine(s)
	if s == a.message.Text() {
		return
	}
	a.message.SetText(s)
	if s != "" {
		log.Print("status: ", s)
	}
}

// oneLine folds a message onto a single line, as error texts joined by
// errors.Join span several.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
