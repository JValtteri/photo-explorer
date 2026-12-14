package gtkui

import (
	"context"
	"fmt"
	"log"
	"reflect"
	"slices"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// runSmoke exercises the live window without user input: header-click
// sorting through core, multi-selection and the status bar, icons, the
// location bar, a clipboard round trip through the display server, and
// Folder activation with Back/Forward/Up. File operations run only in a
// throwaway Folder under $TMPDIR (smoke_ops.go).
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

	a.checkColumns(fail, "start")
	// SortByColumn stands in for a header click: GTK reports both as a new
	// primary sort column, and the app hands the column to ClickFieldHeader.
	click := func(field core.MetadataField) { a.view.SortByColumn(a.cols[field], gtk.SortAscending) }
	checkSort := func(step string, field core.MetadataField, want core.SortDirection) {
		st := a.explorer.CurrentSort()
		got := make([]string, rows)
		for i := range got {
			got[i] = a.model.String(uint(i))
		}
		var exp []string
		for _, e := range a.explorer.Entries() {
			exp = append(exp, e.Path)
		}
		cvs := a.view.Sorter().Cast().(*gtk.ColumnViewSorter)
		indicator := cvs.PrimarySortColumn()
		switch {
		case st.Direction != want || (want != core.SortDefault && st.Field != field):
			fail("sort %s: core state %+v", step, st)
		case !reflect.DeepEqual(got, exp):
			fail("sort %s: list order differs from core", step)
		case want == core.SortDefault && indicator != nil:
			fail("sort %s: default order still shows an arrow on %s", step, indicator.ID())
		case want != core.SortDefault && (indicator == nil || indicator.ID() != string(field) ||
			(cvs.PrimarySortOrder() == gtk.SortDescending) != (want == core.SortDescending)):
			fail("sort %s: header arrow does not match %+v", step, st)
		default:
			log.Printf("smoke: sort %s ok (first=%s)", step, got[0])
		}
	}
	click(core.NameField)
	checkSort("Name ascending", core.NameField, core.SortAscending)
	click(core.NameField)
	checkSort("Name descending", core.NameField, core.SortDescending)
	click(core.NameField)
	checkSort("Name default", core.NameField, core.SortDefault)
	click(core.SizeField)
	checkSort("Size ascending", core.SizeField, core.SortAscending)
	click(core.TypeField)
	checkSort("Type ascending", core.TypeField, core.SortAscending)
	click(core.TypeField)
	checkSort("Type descending", core.TypeField, core.SortDescending)

	a.sel.UnselectAll()
	a.sel.SelectItem(0, false)
	a.sel.SelectItem(2, false)
	if n := len(a.selectedPaths()); n != 2 {
		fail("multi-selection: want 2, got %d", n)
	}
	click(core.NameField)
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
		a.smokeColumns(fail, func() {
			a.smokeColumnSlack(fail, func() {
				a.smokeNavigation(fail, func() {
					a.smokeTree(fail, func() {
						a.smokePreview(fail, func() {
							a.smokePrefs(fail, func() {
								a.smokePolish(fail, func() {
									a.smokeStatus(fail, func() {
										a.smokeGrid(fail, func() {
											a.smokeOps(fail, func() {
												a.smokeLocationTab(fail, func() { a.smokeChildSizes(fail, func() { a.smokeLocationSwitch(fail, a.smokeFinish) }) })
											})
										})
									})
								})
							})
						})
					})
				})
			})
		})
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

// checkColumns compares the columns with core's current profile: fields,
// order and widths, numeric alignment and blank Metadata Fields.
func (a *app) checkColumns(fail func(string, ...any), step string) {
	want := a.explorer.VisibleFields()
	var got []core.MetadataField
	cols := a.view.Columns()
	for i := uint(0); i < cols.NItems(); i++ {
		col := cols.Item(i).Cast().(*gtk.ColumnViewColumn)
		field := core.MetadataField(col.ID())
		got = append(got, field)
		if w := a.explorer.FieldWidth(field); col.FixedWidth() != w {
			fail("%s: %s column width %d, core %d", step, field, col.FixedWidth(), w)
		}
		if last := i == cols.NItems()-1; col.Expand() != last {
			fail("%s: %s column expand=%v, last=%v", step, field, col.Expand(), last)
		}
	}
	if !slices.Equal(got, want) || a.shownProfile != a.explorer.CurrentProfile() {
		fail("%s: columns %v (%s), core %v (%s)", step, got, a.shownProfile, want, a.explorer.CurrentProfile())
		return
	}
	// Background metadata must have reached the rows (applyMetadata).
	for _, e := range a.explorer.Entries() {
		if shown, ok := a.byPath[e.Path]; !ok || shown.Metadata != e.Metadata || shown.IsPhotoFolder != e.IsPhotoFolder {
			fail("%s: %s shows stale metadata", step, e.Name)
			return
		}
	}
	cells := 0
	for _, c := range a.cells {
		e, ok := a.byPath[c.path]
		if !ok {
			continue
		}
		cells++
		if text := e.Metadata.FieldText(c.field); c.label.Text() != text {
			fail("%s: %s cell of %s shows %q, want %q", step, c.field, e.Name, c.label.Text(), text)
		}
		if right := c.label.XAlign() == 1; right != numericFields[c.field] {
			fail("%s: %s cell xalign %v", step, c.field, c.label.XAlign())
		}
	}
	log.Printf("smoke: columns %s ok (%s: %v, %d bound cells)", step, a.shownProfile, got, cells)
}

// smokeColumns checks the header hit-test, the column chooser (show, hide,
// move), a header drag, a debounced width save, that a second Explorer on
// the same configuration sees all of it, and an in-place refresh.
func (a *app) smokeColumns(fail func(string, ...any), done func()) {
	steps := []func(){}
	next := func() {
		step := steps[0]
		steps = steps[1:]
		glib.TimeoutAdd(150, func() bool { step(); return false })
	}
	profile := a.shownProfile
	fields := func() []core.MetadataField { return a.explorer.Profile(profile).Fields }

	header := gtk.BaseWidget(a.view.FirstChild())
	// The header can be wider than the visible list (the preview panel takes
	// room); aim at the middle of the visible part.
	hx, hy := float64(min(header.Width(), a.view.Width()))/2, float64(header.Height())/2
	if !a.isHeaderAt(hx, hy) || a.isHeaderAt(hx, float64(header.Height())+8) {
		fail("header hit-test: header=%v row=%v", a.isHeaderAt(hx, hy), a.isHeaderAt(hx, float64(header.Height())+8))
	}
	a.openChooser(hx, hy)
	if a.chooser == nil || !a.chooser.pop.Visible() {
		fail("column chooser did not open")
		done()
		return
	}
	var added core.MetadataField
	for _, f := range core.AllMetadataFields {
		if !slices.Contains(fields(), f) {
			added = f
			break
		}
	}
	before := slices.Clone(fields())
	steps = append(steps, func() {
		a.chooser.rows[added].check.SetActive(true) // as a click on the check
		if got := fields(); !slices.Equal(got, append(slices.Clone(before), added)) {
			fail("chooser show %s: profile %v", added, got)
		}
		a.checkColumns(fail, "chooser show "+string(added))
		next()
	}, func() {
		a.chooser.rows[added].up.Emit("clicked") // as a click on "Move left"
		n := len(before)
		if got := fields(); len(got) != n+1 || got[n-1] != added {
			fail("chooser move %s left: %v", added, got)
		}
		a.checkColumns(fail, "chooser move left")
		next()
	}, func() {
		// A header drag: GTK moves the column itself.
		second := a.shownFields[1]
		a.view.InsertColumn(0, a.cols[second])
		next()
	}, func() {
		if got := fields(); got[0] != before[1] || got[1] != before[0] {
			fail("header drag: profile %v", got)
		}
		a.checkColumns(fail, "header drag")
		a.view.InsertColumn(0, a.cols[before[0]]) // drag it back
		next()
	}, func() {
		a.checkColumns(fail, "header drag back")
		a.closeChooser()
		a.column(core.TypeField).SetFixedWidth(a.explorer.FieldWidth(core.TypeField) + 37)
		a.column(core.TypeField).SetFixedWidth(a.explorer.FieldWidth(core.TypeField) + 41)
		glib.TimeoutAdd(widthSaveDelay+300, func() bool { next(); return false })
	}, func() {
		if w := a.column(core.TypeField).FixedWidth(); a.explorer.FieldWidth(core.TypeField) != w {
			fail("width not saved: column %d, core %d", w, a.explorer.FieldWidth(core.TypeField))
		} else {
			log.Printf("smoke: width saved (%s %d)", core.TypeField, w)
		}
		restarted, err := core.NewExplorer(context.Background(), a.fs, core.WithConfiguration(config.NewXDG()))
		switch {
		case err != nil:
			fail("restart: %v", err)
		case restarted.CurrentSort() != a.explorer.CurrentSort():
			fail("restart: sort %+v, live %+v", restarted.CurrentSort(), a.explorer.CurrentSort())
		case !reflect.DeepEqual(restarted.Profile(profile), a.explorer.Profile(profile)):
			fail("restart: profile %+v, live %+v", restarted.Profile(profile), a.explorer.Profile(profile))
		default:
			log.Printf("smoke: sort, fields and widths persist (%+v, %v)", restarted.CurrentSort(), restarted.Profile(profile).Fields)
		}
		// Hide the added field again through a fresh chooser.
		a.openChooser(hx, hy)
		a.chooser.rows[added].check.SetActive(false)
		if got := fields(); !slices.Equal(got, before) {
			fail("chooser hide %s: profile %v, want %v", added, got, before)
		}
		a.closeChooser()
		a.checkColumns(fail, "chooser hide "+string(added))

		a.sel.UnselectAll()
		a.sel.SelectItem(1, false)
		a.sel.SelectItem(2, false)
		selected := a.selectedPaths()
		splices := a.splices
		a.afterShow = func() {
			if a.splices != splices || !slices.Equal(a.selectedPaths(), selected) {
				fail("refresh: model replaced=%v selection %v, want %v", a.splices != splices, a.selectedPaths(), selected)
			} else {
				log.Printf("smoke: refresh updates rows in place (%d selected)", len(selected))
			}
			done()
		}
		a.run("refresh", a.explorer.Refresh)
	})
	next()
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
		a.checkColumns(fail, step)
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

// smokeLocationSwitch checks that switching to another mount cancels the old
// Explorer's context before the new one lists, so its metadata reads and
// Folder Size scans stop (ticket 31). trash:/// is a GIO root that needs no
// network; its listing is never shown because the smoke switches straight
// back to the start Folder.
func (a *app) smokeLocationSwitch(fail func(string, ...any), done func()) {
	start, first := a.explorer.CurrentFolder(), a.exCtx
	a.openLocation("trash:///")
	second := a.exCtx
	if first.Err() == nil || second.Err() != nil {
		fail("location switch: old context err=%v, new context err=%v", first.Err(), second.Err())
	}
	a.afterShow = func() {
		switch {
		case second.Err() == nil:
			fail("location switch back: trash:/// context not cancelled")
		case a.exCtx.Err() != nil || a.explorer.CurrentFolder() != start:
			fail("location switch back: at %q, context err=%v", a.explorer.CurrentFolder(), a.exCtx.Err())
		default:
			log.Printf("smoke: location switch ok (old Explorer contexts cancelled)")
		}
		done()
	}
	a.openLocation(start)
}

func (a *app) smokeFinish() {
	fmt.Println(map[bool]string{true: "SMOKE PASS", false: "SMOKE FAIL"}[a.exitCode == 0])
	a.gapp.Quit()
}

// headerWidth is the allocated width of a column's header title, the
// header row's children being in column order.
func (a *app) headerWidth(field core.MetadataField) int {
	i := slices.Index(a.shownFields, field)
	if i < 0 {
		return -1
	}
	w := gtk.BaseWidget(a.view.FirstChild()).FirstChild()
	for ; w != nil && i > 0; i-- {
		w = gtk.BaseWidget(w).NextSibling()
	}
	if w == nil {
		return -1
	}
	return gtk.BaseWidget(w).Width()
}

// smokeColumnSlack narrows the profile to Name and Type so the columns
// leave spare room, grows the window, and checks that Name keeps its width
// while the last column takes the extra room.
func (a *app) smokeColumnSlack(fail func(string, ...any), done func()) {
	if a.win.IsMaximized() {
		log.Printf("smoke: column slack skipped (maximized)")
		done()
		return
	}
	p := columnProfile(a.shownProfile)
	before := slices.Clone(a.profileFields(p))
	a.fieldsEdited(p, a.setProfileFields(p, []core.MetadataField{core.NameField, core.TypeField}))
	a.checkColumns(fail, "slack")
	w, h := a.win.Width(), a.win.Height()
	glib.TimeoutAdd(300, func() bool {
		name, typ, viewW := a.headerWidth(core.NameField), a.headerWidth(core.TypeField), a.view.Width()
		a.win.SetDefaultSize(w+200, h)
		glib.TimeoutAdd(500, func() bool {
			gotName, gotType := a.headerWidth(core.NameField), a.headerWidth(core.TypeField)
			switch {
			case a.view.Width() <= viewW:
				fail("column slack: view did not grow (%d -> %d)", viewW, a.view.Width())
			case gotName != name:
				fail("column slack: Name %d -> %d when the window grew", name, gotName)
			case gotType <= typ:
				fail("column slack: last column Type %d -> %d", typ, gotType)
			default:
				log.Printf("smoke: column slack ok (Name %d, Type %d -> %d, view %d -> %d)", name, typ, gotType, viewW, a.view.Width())
			}
			a.win.SetDefaultSize(w, h)
			a.fieldsEdited(p, a.setProfileFields(p, before))
			a.checkColumns(fail, "slack restored")
			glib.TimeoutAdd(300, func() bool { done(); return false })
			return false
		})
		return false
	})
}
