package gtkui

import (
	"context"
	"slices"
	"time"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// listCell covers *gtk.ListItem and *gtk.ColumnViewCell. GTK >= 4.12 hands
// ColumnView factories a GtkColumnViewCell (a C subclass of GtkListItem),
// which gotk4 wraps as an unrelated Go type.
type listCell interface {
	Item() *coreglib.Object
	SetChild(gtk.Widgetter)
}

// cell is one bound ColumnView cell. root is the cell's child widget: the
// label, or for the Name column a box holding the icon and the label.
type cell struct {
	root  gtk.Widgetter
	label *gtk.Label
	icon  *gtk.Image // Name column only
	field core.MetadataField
	path  string
}

func (a *app) buildDetail() gtk.Widgetter {
	a.model = gtk.NewStringList(nil)
	a.sel = gtk.NewMultiSelection(a.model)
	a.sel.ConnectSelectionChanged(func(_, _ uint) {
		paths := a.selectedPaths()
		a.explorer.SetSelection(paths)
		a.selectionChanged(paths)
		a.focusPreview()
		a.updateActions()
	})
	a.view = gtk.NewColumnView(a.sel)
	a.view.SetShowColumnSeparators(true)
	a.view.SetReorderable(true) // header drags; see onColumnsChanged
	a.cols = map[core.MetadataField]*gtk.ColumnViewColumn{}
	a.widthTimers = map[core.MetadataField]glib.SourceHandle{}
	// Columns come from core's profile once the first Folder is listed.
	a.view.Sorter().ConnectChanged(func(gtk.SorterChange) { a.onSortChanged() })
	a.view.Columns().ConnectItemsChanged(func(_, _, _ uint) { a.onColumnsChanged() })
	a.buildHeaderMenu()
	a.buildContextMenu()
	// activate fires on double-click and Enter.
	a.view.ConnectActivate(a.activate)
	a.view.AddController(a.listKeys())

	a.scroll = gtk.NewScrolledWindow()
	a.scroll.SetVExpand(true)
	a.scroll.SetChild(a.view)
	// One drop target for the whole list. Per-cell targets nested inside a
	// list-wide one made GTK 4.18 on Wayland lose track of the current drop
	// (gtk_drop_target_handle_event assertions) and drops never arrived.
	a.scroll.AddController(a.dropTarget(dropZone{rowAt: a.folderRowAt, highlight: a.setDropRow, fallback: true}))
	return a.scroll
}

// activate opens a Folder in the detail view, or a File with the desktop's
// default application. Enter on a row of a multi-selection opens the
// whole selection.
func (a *app) activate(pos uint) {
	if a.sel.IsSelected(pos) && a.sel.Selection().Size() > 1 {
		a.openSelection()
		return
	}
	e, ok := a.byPath[a.model.String(pos)]
	if !ok {
		return
	}
	if e.Kind == core.FolderKind {
		a.navigateTo(e.Path)
		return
	}
	a.launch(e.Path)
}

func (a *app) launch(p string) {
	launcher := gtk.NewFileLauncher(a.fs.file(p))
	launcher.Launch(a.ctx, &a.win.Window, func(res gio.AsyncResulter) {
		if err := launcher.LaunchFinish(res); err != nil {
			a.setFileStatus("open " + p + ": " + err.Error())
		}
	})
}

// entryIcon returns the themed icon for an Entry's content type, cached per
// type. GIO maps it through the desktop's icon theme (Breeze on KDE).
func (a *app) entryIcon(e core.Entry) *gio.Icon {
	ct := contentTypeFor(e)
	icon, ok := a.icons[ct]
	if !ok {
		icon = gio.ContentTypeGetIcon(ct)
		a.icons[ct] = icon
	}
	return icon
}

// cellFactory builds one column's cells. Every cell is a drag source; the
// single list-wide drop target finds the cell under the pointer by its root.
func (a *app) cellFactory(field core.MetadataField) *gtk.SignalListItemFactory {
	f := gtk.NewSignalListItemFactory()
	f.ConnectSetup(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := &cell{label: gtk.NewLabel(""), field: field}
		c.label.SetXAlign(0)
		if numericFields[field] {
			c.label.SetXAlign(1)
		}
		c.label.SetHExpand(true)
		c.label.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		c.root = c.label
		if field == core.NameField {
			box := gtk.NewBox(gtk.OrientationHorizontal, 6)
			c.icon = gtk.NewImage()
			c.icon.SetIconSize(gtk.IconSizeNormal)
			box.Append(c.icon)
			box.Append(c.label)
			c.root = box
		}
		a.cells[obj.Native()] = c
		a.roots[widgetID(c.root)] = c
		gtk.BaseWidget(c.root).AddController(a.dragSource(func() string { return c.path }))
		li.SetChild(c.root)
	})
	f.ConnectBind(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := a.cells[obj.Native()]
		c.path = li.Item().Cast().(*gtk.StringObject).String()
		a.bindCell(c)
	})
	// An unbound cell keeps its widgets for reuse but shows no Entry, so
	// in-place updates (show, applyMetadata) must skip it.
	f.ConnectUnbind(func(obj *coreglib.Object) {
		if c, ok := a.cells[obj.Native()]; ok {
			c.path = ""
		}
	})
	f.ConnectTeardown(func(obj *coreglib.Object) {
		if c, ok := a.cells[obj.Native()]; ok {
			delete(a.roots, widgetID(c.root))
			delete(a.cells, obj.Native())
		}
	})
	return f
}

// bindCell shows the cell's Entry. A blank Metadata Field stays blank. A
// cell whose Entry is no longer listed (one left behind by a removed column)
// forgets its Path, so later in-place updates skip it.
func (a *app) bindCell(c *cell) {
	e, ok := a.byPath[c.path]
	if !ok {
		c.path = ""
	}
	c.label.SetText(e.Metadata.FieldText(c.field))
	if c.icon != nil {
		c.icon.SetFromGIcon(a.entryIcon(e))
	}
	root := gtk.BaseWidget(c.root)
	if c.path != "" && c.path == a.dropRow {
		root.AddCSSClass("drop-row")
	} else {
		root.RemoveCSSClass("drop-row")
	}
}

func (a *app) selectedPaths() []string {
	bits := a.sel.Selection()
	paths := make([]string, 0, bits.Size())
	for i := uint64(0); i < bits.Size(); i++ {
		paths = append(paths, a.model.String(bits.Nth(uint(i))))
	}
	return paths
}

// show applies core's profile to the columns and shows the Entries in
// core's sort order. When the same Folder lists the same Entries in the same
// order (a refresh, or metadata that changed), the bound cells are updated
// in place, so selection and scroll position stay. Otherwise the model is
// replaced, keeping the selection of Entries that are still listed and, in
// the same Folder, the scroll position.
func (a *app) show(entries []core.Entry) {
	// Photo metadata may have arrived since the command returned; core's
	// current Entries for the same listing are then fresher.
	if latest := a.explorer.Entries(); samePathSet(latest, entries) {
		entries = latest
	}
	a.syncColumns()
	a.showRows(entries)
	a.explorer.SetSelection(a.selectedPaths())
	a.refreshNavigation()
	a.syncTree()
	a.showMetadataStatus(true)
	a.refreshSummary()
	a.updateActions()
	if hook := a.afterShow; hook != nil {
		// Smoke steps check the settled listing, after background metadata.
		a.afterShow = nil
		a.whenMetadataSettled(hook)
	}
}

// applyMetadata shows Photo metadata that core read in the background for
// the listing on screen: rows update in place, or move under a Metadata
// Field sort with selection and scroll position kept, and the columns
// switch when the Folder turns into a Photo Folder. changed lists the Paths
// core reported; the preview refreshes when one of them is selected.
// Child Folder sizes measured in the background are applied the same way.
func (a *app) applyMetadata(changed []string) {
	latest := a.explorer.Entries()
	if a.explorer.CurrentFolder() != a.shownFolder || !samePathSet(latest, a.entries) {
		return // a newer listing is on its way through show
	}
	a.syncColumns()
	a.showRows(latest)
	a.showMetadataStatus(false)
	if slices.ContainsFunc(a.selectedPaths(), func(p string) bool { return slices.Contains(changed, p) }) {
		a.focusPreview()
	}
}

// whenMetadataSettled runs fn on the main loop once the current listing's
// background metadata has been read and its updates applied. That covers the
// photo-metadata stream and the child Folder size scans: the latter publish
// through their own listener, so WaitForMetadata alone does not wait for
// them and a check comparing rows with core races them.
func (a *app) whenMetadataSettled(fn func()) {
	explorer, ctx := a.explorer, a.exCtx
	go func() {
		_ = explorer.WaitForMetadata(ctx)
		waitChildSizes(explorer, ctx)
		// Updates were queued on the main loop before the wait ended, so
		// this idle callback runs after them.
		glib.IdleAdd(fn)
	}()
}

// waitChildSizes blocks until no Entry of the current listing is a child
// Folder still being measured, or ctx is done or the deadline passes. It
// waits on the same state the core tests wait on (childsizes_test.go): the
// Size column streams child Folder sizes in the background (tickets 46,
// 49), outside the photo-metadata stream WaitForMetadata covers.
func waitChildSizes(explorer *core.Explorer, ctx context.Context) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		calculating := false
		for _, entry := range explorer.Entries() {
			if entry.Metadata.FolderSize == core.FolderSizeCalculating {
				calculating = true
				break
			}
		}
		if !calculating || time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// samePathSet reports whether two listings hold the same Entries, in any
// order.
func samePathSet(a, b []core.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	paths := make(map[string]bool, len(a))
	for _, e := range a {
		paths[e.Path] = true
	}
	for _, e := range b {
		if !paths[e.Path] {
			return false
		}
	}
	return true
}

func (a *app) showRows(entries []core.Entry) {
	folder := a.explorer.CurrentFolder()
	sorted := core.SortEntries(entries, a.explorer.CurrentSort())
	paths := make([]string, len(sorted))
	byPath := make(map[string]core.Entry, len(sorted))
	for i, e := range sorted {
		byPath[e.Path] = e
		paths[i] = e.Path
	}
	samePlace := folder == a.shownFolder
	inPlace := samePlace && slices.EqualFunc(paths, a.entries, func(p string, e core.Entry) bool { return p == e.Path })
	a.entries, a.byPath, a.shownFolder = sorted, byPath, folder
	if !samePlace {
		a.thumbs.queue.cancelAll() // the old Folder's tiles are going
	}
	if inPlace {
		for _, c := range a.cells {
			if c.path != "" {
				a.bindCell(c)
			}
		}
		for _, t := range a.tiles {
			if t.path != "" {
				a.bindTile(t)
			}
		}
		return
	}
	selected := map[string]bool{}
	for _, p := range a.selectedPaths() {
		selected[p] = true
	}
	vadj := a.listScroll().VAdjustment()
	scrollTo := 0.0
	if samePlace {
		scrollTo = vadj.Value()
	}
	refocus := len(paths) == 0 && a.dropListFocus()
	a.splices++
	a.model.Splice(0, a.model.NItems(), paths)
	if refocus {
		glib.IdleAdd(a.focusEmptyList)
	}
	for i, p := range paths {
		if selected[p] {
			a.sel.SelectItem(uint(i), false)
		}
	}
	vadj.SetValue(scrollTo)
	// The list may clamp the value before it has laid out the new rows.
	glib.IdleAdd(func() { vadj.SetValue(scrollTo) })
}

// dropListFocus clears the keyboard focus when it is on a list row that an
// empty listing is about to destroy (ticket 45). GTK 4.18 does not hand it
// to the emptied list but moves it Tab-forward from the window, often
// onto a selectable preview label; gtk_label_grab_focus then checks the old
// focus after the window dropped its last reference to the destroyed row,
// a use-after-free that logs a gtk_widget_is_ancestor critical.
// It reports whether it did.
func (a *app) dropListFocus() bool {
	if !a.listHasFocus() {
		return false
	}
	a.win.SetFocus(nil)
	return true
}

// listHasFocus reports whether the keyboard focus is in the shown view.
func (a *app) listHasFocus() bool {
	focus := a.win.Focus()
	if focus == nil {
		return false
	}
	view := a.listView()
	return widgetID(focus) == widgetID(view) || gtk.BaseWidget(focus).IsAncestor(view)
}

// focusEmptyList gives the focus dropListFocus cleared back to the list
// view, so Backspace, Alt+Up, Ctrl+L and typing work as before. Being
// empty, the list keeps the focus itself. Something that took the focus
// meanwhile keeps it.
func (a *app) focusEmptyList() {
	if a.win.Focus() == nil {
		a.focusList()
	}
}
