package gtkui

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
)

// smokeGrid switches to the grid with Ctrl+2 and back with Ctrl+1 (ticket
// 44): the selection and keyboard focus carry over, tiles bind with the
// Entries' Names, type-ahead and the rename popover work in the grid, and
// the hidden grid lets go of its tiles.
func (a *app) smokeGrid(fail func(string, ...any), done func()) {
	first, second := a.model.String(0), a.model.String(1)
	a.selectPaths(first, second)
	a.focusList()
	if !a.onKey(gdk.KEY_2, gdk.ControlMask) || !a.gridShown() || !a.gridToggle.Active() || a.listToggle.Active() {
		fail("grid: Ctrl+2 did not show the grid")
		done()
		return
	}
	switch {
	case a.grid.Model() == nil:
		fail("grid: no model")
	case a.sel.Selection().Size() != 2:
		fail("grid: selection not kept (%d selected)", a.sel.Selection().Size())
	case !a.listHasFocus():
		fail("grid: keyboard focus did not follow to the grid")
	}
	// Tiles bind once the grid is laid out.
	start := time.Now()
	glib.TimeoutAdd(50, func() bool {
		bound := 0
		named := false
		for _, t := range a.tiles {
			if t.path != "" {
				bound++
				named = named || (t.path == first && t.label.Text() == a.byPath[first].Name)
			}
		}
		if (bound == 0 || !named) && time.Since(start) < 3*time.Second {
			return true
		}
		if bound == 0 || !named {
			fail("grid: tiles not bound (%d bound, first named %v)", bound, named)
		} else {
			log.Printf("smoke: grid shows %d tiles, selection kept", bound)
		}
		a.smokeGridThumbs(fail, func() {
			a.smokeGridKeys(fail)
			a.onKey(gdk.KEY_1, gdk.ControlMask)
			switch {
			case a.gridShown() || !a.listToggle.Active():
				fail("grid: Ctrl+1 did not show the list")
			case a.grid.Model() != nil:
				fail("grid: hidden grid kept the model")
			case a.thumbs.queue.waiting() != 0:
				fail("grid: %d thumbnail loads still queued after switching to the list", a.thumbs.queue.waiting())
			case a.sel.Selection().Size() != 1:
				fail("list: selection from the grid not kept (%d selected)", a.sel.Selection().Size())
			case !a.listHasFocus():
				fail("list: keyboard focus did not follow back to the list")
			default:
				log.Print("smoke: grid and list switch both ways")
			}
			a.sel.UnselectAll()
			done()
		})
		return false
	})
}

// smokeGridThumbs waits for a bound Photo tile to show its thumbnail
// (ticket 50), and checks that non-Photo tiles keep their icon.
func (a *app) smokeGridThumbs(fail func(string, ...any), done func()) {
	if !slices.ContainsFunc(a.entries, hasThumb) {
		log.Print("smoke: grid thumbnails skipped (no Photos in the start Folder)")
		done()
		return
	}
	start := time.Now()
	glib.TimeoutAdd(50, func() bool {
		var photo, shown string
		for _, t := range a.tiles {
			e, ok := a.byPath[t.path]
			if !ok {
				continue
			}
			switch {
			case hasThumb(e) && t.thumb:
				shown = e.Name
			case hasThumb(e):
				photo = e.Name
			case t.thumb:
				fail("grid: %s is not a Photo but shows a thumbnail", e.Name)
			}
		}
		if shown == "" && time.Since(start) < 10*time.Second {
			return true
		}
		if shown == "" {
			fail("grid: no thumbnail loaded (bound Photo %q, %d delivered)", photo, a.thumbs.loaded)
		} else {
			log.Printf("smoke: grid shows a thumbnail for %s (%d loaded, %d cached)", shown, a.thumbs.loaded, a.thumbs.cache.len())
		}
		done()
		return false
	})
}

// smokeGridKeys checks type-ahead and the rename popover in the grid.
func (a *app) smokeGridKeys(fail func(string, ...any)) {
	last := a.entries[len(a.entries)-1]
	a.sel.UnselectAll()
	a.typeahead = typeahead{}
	a.typeAhead([]rune(last.Name)[0], time.Now())
	paths := a.selectedPaths()
	if len(paths) != 1 || !strings.EqualFold(a.byPath[paths[0]].Name[:1], last.Name[:1]) {
		fail("grid: type-ahead %q selected %v", last.Name[:1], paths)
		a.selectPaths(last.Path)
	}
	a.activateAction("rename")
	p := a.ops.prompt
	if p == nil || !p.pop.Visible() || p.pop.Parent() == nil || widgetID(p.pop.Parent()) != widgetID(a.grid) {
		fail("grid: rename popover not shown on the grid")
	} else {
		log.Print("smoke: type-ahead and rename popover work in the grid")
	}
	a.closePrompt()
	a.focusList()
}
