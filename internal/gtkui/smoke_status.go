package gtkui

import (
	"log"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// smokeStatus checks ticket 37: Photos without Photo metadata raise no
// status message, the message label stays one line however long the text,
// and a message about a file clears when the selection changes while other
// messages stay.
func (a *app) smokeStatus(fail func(string, ...any), done func()) {
	a.whenMetadataSettled(func() {
		for _, problem := range a.explorer.MetadataProblems() {
			if strings.Contains(problem, "no Exif") || strings.Contains(problem, "no Photo metadata") {
				fail("missing metadata reported as a read error: %q", problem)
			}
		}
		if text := a.message.Text(); strings.Contains(text, "no Photo metadata") || strings.Contains(text, "no Exif") {
			fail("missing metadata in the status bar: %q", text)
		}
		pngs := 0
		for _, e := range a.entries {
			if strings.HasSuffix(strings.ToLower(e.Name), ".png") {
				pngs++
			}
		}
		log.Printf("smoke: %d PNGs listed, status %q, %d read errors", pngs, a.message.Text(), len(a.explorer.MetadataProblems()))

		_, oneLineHeight, _, _ := a.message.Measure(gtk.OrientationVertical, -1)
		barWidth, _, _, _ := a.message.Measure(gtk.OrientationHorizontal, -1)
		long := strings.Repeat("a long message about a Photo that cannot be read\n", 12)
		a.setStatus(long)
		_, height, _, _ := a.message.Measure(gtk.OrientationVertical, -1)
		width, _, _, _ := a.message.Measure(gtk.OrientationHorizontal, -1)
		switch {
		case strings.Contains(a.message.Text(), "\n"):
			fail("status message kept line breaks")
		case height != oneLineHeight || width != barWidth:
			fail("status bar grew: height %d→%d, minimum width %d→%d", oneLineHeight, height, barWidth, width)
		default:
			log.Printf("smoke: status message stays one line (height %d)", height)
		}

		if a.model.NItems() < 2 {
			fail("status: need 2 Entries, have %d", a.model.NItems())
			done()
			return
		}
		a.selectPaths(a.model.String(0))
		a.setStatus("operation done")
		a.selectPaths(a.model.String(1))
		if a.message.Text() != "operation done" {
			fail("selection change cleared an operation message: %q", a.message.Text())
		}
		a.setFileStatus("x.jpg: " + core.ErrNoPhotoMetadata.Error())
		a.selectPaths(a.model.String(0))
		if a.message.Text() != "" {
			fail("file message kept after the selection changed: %q", a.message.Text())
		} else {
			log.Printf("smoke: file message cleared on selection change")
		}
		a.setFileStatus("x.jpg: a file message")
		a.showMetadataStatus(true)
		if a.message.Text() != a.explorer.Status() {
			fail("Folder status %q, core says %q", a.message.Text(), a.explorer.Status())
		}
		a.smokeEscape(fail)
		a.sel.UnselectAll()
		done()
	})
}

// smokeEscape checks ticket 39: Escape in the list or the tree clears the
// selection and a file message, the status bar shows the Folder totals
// again, and Escape in the location field leaves the selection alone.
func (a *app) smokeEscape(fail func(string, ...any)) {
	a.sel.UnselectAll()
	folderSummary := a.explorer.StatusSummary().Text
	escape := func(where string, focus func() bool) {
		a.selectPaths(a.model.String(0), a.model.String(1))
		if a.explorer.StatusSummary().Text == folderSummary {
			fail("Escape (%s): selection summary same as Folder summary %q", where, folderSummary)
		}
		a.setFileStatus("x.jpg: a file message")
		if !focus() {
			fail("Escape (%s): could not focus", where)
			return
		}
		handled := a.onKey(gdk.KEY_Escape, 0)
		switch {
		case !handled:
			fail("Escape (%s): not handled", where)
		case a.sel.Selection().Size() != 0:
			fail("Escape (%s): %d rows still selected", where, a.sel.Selection().Size())
		case a.message.Text() != "":
			fail("Escape (%s): file message kept: %q", where, a.message.Text())
		case a.explorer.StatusSummary().Text != folderSummary:
			fail("Escape (%s): summary %q, want Folder totals %q", where, a.explorer.StatusSummary().Text, folderSummary)
		default:
			log.Printf("smoke: Escape in the %s clears the selection (%q)", where, folderSummary)
		}
	}
	escape("list", a.view.GrabFocus)
	if !a.treeScroll.Visible() {
		a.setTreeVisible(true)
		defer a.setTreeVisible(false)
	}
	escape("tree", a.treeView.GrabFocus)

	a.selectPaths(a.model.String(0))
	a.editLocation()
	if a.onKey(gdk.KEY_Escape, 0) {
		fail("Escape in the location field reached the selection")
	}
	if a.sel.Selection().Size() != 1 {
		fail("Escape in the location field changed the selection")
	}
	a.showCrumbs()
}
