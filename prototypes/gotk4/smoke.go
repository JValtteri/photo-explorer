package main

import (
	"fmt"
	"log"
	"reflect"
	"slices"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// runSmoke exercises the live window without user input: header-click
// sorting through core, multi-selection and the status bar, icons, the
// location bar, a clipboard round trip through the display server, and
// Folder activation with Back/Forward/Up. It never changes the filesystem.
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
	if st := a.explorer.StatusSummary(); st.Kind != core.StatusSelection || st.Count != 2 {
		fail("status after selecting 2: %+v", st)
	}
	a.smokeIcons(fail)
	a.smokeLocationBar(fail)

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
		if got, want := a.summary.Text(), a.explorer.StatusSummary().Text; got != want {
			fail("status bar shows %q, core says %q", got, want)
		} else {
			log.Printf("smoke: status bar ok (%q)", got)
		}
		a.smokeNavigation(fail, func() { a.smokeTree(fail, a.smokeFinish) })
	})
}

// smokeIcons checks every Entry gets a themed icon, Folders the folder one,
// and that bound Name cells show it.
func (a *app) smokeIcons(fail func(string, ...any)) {
	for _, e := range a.entries {
		icon := a.entryIcon(e)
		if icon == nil {
			fail("no icon for %s", e.Name)
			continue
		}
		if e.Kind == core.FolderKind {
			if names := themedNames(icon); !slices.Contains(names, "folder") {
				fail("Folder %s icon names %v", e.Name, names)
			}
		}
	}
	shown := 0
	for _, c := range a.cells {
		if c.icon != nil && c.path != "" && c.icon.GIcon() != nil {
			shown++
		}
	}
	if shown == 0 {
		fail("no Name cell shows an icon")
	}
	log.Printf("smoke: icons ok (%d content types, %d Name cells with icons)", len(a.icons), shown)
}

func themedNames(icon *gio.Icon) []string {
	if t, ok := icon.Cast().(*gio.ThemedIcon); ok {
		return t.Names()
	}
	return nil
}

func (a *app) smokeLocationBar(fail func(string, ...any)) {
	if a.crumbs.FirstChild() == nil {
		fail("no breadcrumbs")
	}
	a.editLocation()
	if a.locStack.VisibleChildName() != "entry" || a.locEntry.Text() != a.locationText() {
		fail("Ctrl+L: stack=%s text=%q", a.locStack.VisibleChildName(), a.locEntry.Text())
	}
	a.showCrumbs()
	if a.locStack.VisibleChildName() != "crumbs" {
		fail("Escape: stack=%s", a.locStack.VisibleChildName())
	}
	log.Printf("smoke: location bar ok")
}

// smokeNavigation activates the first Folder row, then goes Back and
// Forward, checking history buttons and breadcrumbs after each step. It is
// skipped when the start Folder has no child Folder.
func (a *app) smokeNavigation(fail func(string, ...any), done func()) {
	start := a.explorer.CurrentFolder()
	var folder string
	var pos uint
	for i, e := range a.entries {
		if e.Kind == core.FolderKind {
			folder, pos = e.Path, uint(i)
			break
		}
	}
	if folder == "" {
		log.Printf("smoke: navigation skipped (no child Folder)")
		done()
		return
	}
	check := func(step, want string, back, forward bool) {
		crumbs := a.explorer.Breadcrumbs()
		switch {
		case a.explorer.CurrentFolder() != want:
			fail("%s: at %s, want %s", step, a.explorer.CurrentFolder(), want)
		case crumbs[len(crumbs)-1].Path != want:
			fail("%s: last breadcrumb %+v", step, crumbs[len(crumbs)-1])
		case a.back.Sensitive() != back || a.forward.Sensitive() != forward || !a.up.Sensitive():
			fail("%s: back=%v forward=%v up=%v", step, a.back.Sensitive(), a.forward.Sensitive(), a.up.Sensitive())
		default:
			log.Printf("smoke: %s ok (%s)", step, want)
		}
	}
	a.afterShow = func() {
		check("open Folder", folder, true, false)
		a.afterShow = func() {
			check("back", start, false, true)
			a.afterShow = func() {
				check("forward", folder, true, false)
				a.afterShow = func() { check("up", start, true, false); done() }
				a.goUp()
			}
			a.goForward()
		}
		a.goBack()
	}
	a.activate(pos)
}

// whenRevealed runs fn once the tree has expanded to the current Folder.
func (a *app) whenRevealed(fn func()) {
	if a.treeReveal == "" {
		fn()
		return
	}
	a.afterReveal = fn
}

// smokeTree checks the folder tree: roots, that it follows navigation,
// that selecting a child Folder row navigates, that drop hit-testing finds
// the row, that Folders listed as empty lose their expander, and F9.
func (a *app) smokeTree(fail func(string, ...any), done func()) {
	if got := a.treeRoots.NItems(); int(got) != len(a.treeRootPaths) || got == 0 {
		fail("tree roots: %d", got)
	}
	selected := func() string {
		if item := a.treeSel.SelectedItem(); item != nil {
			return rowPath(item.Cast().(*gtk.TreeListRow))
		}
		return ""
	}
	start := a.explorer.CurrentFolder()
	tries := 0
	var check func()
	check = func() {
		if got := selected(); got != start {
			fail("tree selects %q, current Folder %q", got, start)
		} else if tries == 0 {
			log.Printf("smoke: tree follows navigation (%s)", start)
		}
		// The current Folder's own children load once its row is bound.
		n := a.treeNodes[start]
		if (n == nil || !n.loaded) && tries < 20 {
			tries++
			glib.TimeoutAdd(100, func() bool { check(); return false })
			return
		}
		if n == nil || !n.loaded || len(n.children) == 0 {
			log.Printf("smoke: tree navigation skipped (no child Folder)")
			a.smokeTreeRows(fail)
			done()
			return
		}
		child := n.children[0]
		row := a.treeSel.SelectedItem().Cast().(*gtk.TreeListRow)
		row.SetExpanded(true)
		childRow := row.ChildRow(0)
		a.afterShow = func() {
			a.whenRevealed(func() {
				if a.explorer.CurrentFolder() != child || selected() != child {
					fail("tree select: at %s, tree selects %s, want %s", a.explorer.CurrentFolder(), selected(), child)
				} else {
					log.Printf("smoke: tree row navigates (%s)", child)
				}
				// Let the list lay out the new rows before hit-testing them.
				glib.TimeoutAdd(300, func() bool {
					a.smokeTreeRows(fail)
					a.afterShow = func() {
						a.whenRevealed(func() {
							if selected() != start {
								fail("after Up the tree selects %s, want %s", selected(), start)
							} else {
								log.Printf("smoke: tree follows Up (%s)", start)
							}
							done()
						})
					}
					a.goUp()
					return false
				})
			})
		}
		a.treeSel.SetSelected(childRow.Position())
	}
	a.whenRevealed(check)
}

func (a *app) smokeTreeRows(fail func(string, ...any)) {
	hits := 0
	for _, c := range a.treeCells {
		if c.path == "" || !c.root.Mapped() {
			continue
		}
		x, y, ok := c.root.TranslateCoordinates(a.treeScroll, 4, 4)
		if !ok || x < 0 || y < 0 || x >= float64(a.treeScroll.Width()) || y >= float64(a.treeScroll.Height()) {
			continue // bound but scrolled out of view
		}
		if got := a.treeFolderAt(x, y); got != c.path {
			fail("tree drop hit-test at row %s found %q", c.path, got)
		}
		hits++
	}
	if hits == 0 {
		fail("no tree row to hit-test")
	}
	leaves := 0
	for i := uint(0); i < a.treeModel.NItems(); i++ {
		row := a.treeModel.Row(i)
		if n := a.treeNodes[rowPath(row)]; n != nil && n.loaded && len(n.children) == 0 {
			leaves++
			if row.IsExpandable() {
				fail("empty Folder %s still has an expander", rowPath(row))
			}
		}
	}
	log.Printf("smoke: tree rows ok (%d hit-tested, %d leaves without expander)", hits, leaves)

	width := a.paned.Position()
	a.treeToggle.SetActive(false) // as a click on the toolbar button
	hidden := !a.treeScroll.Visible()
	a.setTreeVisible(true) // as F9
	if !hidden || !a.treeScroll.Visible() || !a.treeToggle.Active() || a.paned.Position() != width {
		fail("tree toggle: hidden=%v visible=%v position=%d want %d", hidden, a.treeScroll.Visible(), a.paned.Position(), width)
	} else {
		log.Printf("smoke: tree toggle ok (width %d)", width)
	}
}

func (a *app) smokeFinish() {
	fmt.Println(map[bool]string{true: "SMOKE PASS", false: "SMOKE FAIL"}[a.exitCode == 0])
	a.gapp.Quit()
}
