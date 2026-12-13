package main

import (
	"fmt"
	"log"
	"reflect"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// runSmoke exercises the live window without user input: header-click
// sorting through core, multi-selection, and a clipboard round trip through
// the display server. It never changes the filesystem.
func (a *app) runSmoke() {
	fail := func(format string, args ...any) {
		log.Printf("SMOKE FAIL: "+format, args...)
		a.exitCode = 1
	}
	rows := int(a.model.NItems())
	log.Printf("smoke: %d rows, %d columns", rows, a.view.Columns().NItems())
	if rows < 3 {
		fail("need a Folder with at least 3 Entries, got %d", rows)
		a.gapp.Quit()
		return
	}

	checkSort := func(field core.MetadataField, dir gtk.SortType, want core.SortDirection) {
		a.view.SortByColumn(a.cols[field], dir)
		expected := core.SortEntries(a.raw, core.SortState{Field: field, Direction: want})
		got := make([]string, rows)
		for i := range got {
			got[i] = a.model.String(uint(i))
		}
		exp := make([]string, len(expected))
		for i, e := range expected {
			exp[i] = e.Path
		}
		if a.sort.Field != field || a.sort.Direction != want || !reflect.DeepEqual(got, exp) {
			fail("sort %s/%v: state=%+v order mismatch", field, want, a.sort)
			return
		}
		log.Printf("smoke: sort %s %v ok (first=%s)", field, want, got[0])
	}
	checkSort(core.NameField, gtk.SortDescending, core.SortDescending)
	checkSort(core.SizeField, gtk.SortAscending, core.SortAscending)
	checkSort(core.ModifiedField, gtk.SortDescending, core.SortDescending)
	a.view.SortByColumn(nil, gtk.SortAscending)
	if a.sort.Direction != core.SortDefault {
		fail("clearing sort left %+v", a.sort)
	}

	a.sel.UnselectAll()
	a.sel.SelectItem(0, false)
	a.sel.SelectItem(2, false)
	if n := len(a.selectedPaths()); n != 2 {
		fail("multi-selection: want 2, got %d", n)
	}
	a.view.SortByColumn(a.cols[core.NameField], gtk.SortDescending)
	if n := len(a.selectedPaths()); n != 2 {
		fail("selection lost across re-sort: %d", n)
	}
	a.sel.SelectAll()
	if n := len(a.selectedPaths()); n != rows {
		fail("select all: want %d, got %d", rows, n)
	}

	a.sel.UnselectAll()
	a.sel.SelectItem(0, false)
	a.sel.SelectItem(1, false)
	want := []string{a.fs.URI(a.model.String(0)), a.fs.URI(a.model.String(1))}
	a.copySelection(true)
	a.readClipboard(func(cut bool, uris []string, err error) {
		switch {
		case err != nil:
			fail("clipboard read: %v", err)
		case !cut || !reflect.DeepEqual(uris, want):
			fail("clipboard: cut=%v uris=%v want %v", cut, uris, want)
		default:
			log.Printf("smoke: clipboard round trip ok (%d URIs, cut)", len(uris))
		}
		a.win.Clipboard().SetText("")
		fmt.Println(map[bool]string{true: "SMOKE PASS", false: "SMOKE FAIL"}[a.exitCode == 0])
		a.gapp.Quit()
	})
}
