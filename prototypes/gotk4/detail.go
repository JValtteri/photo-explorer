package main

import (
	"context"
	"slices"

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
		a.explorer.SetSelection(a.selectedPaths())
		a.focusPreview()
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
	// activate fires on double-click and Enter.
	a.view.ConnectActivate(a.activate)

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
// default application.
func (a *app) activate(pos uint) {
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
			a.setStatus("open " + p + ": " + err.Error())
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
		gtk.BaseWidget(c.root).AddController(a.dragSource(c))
		li.SetChild(c.root)
	})
	f.ConnectBind(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := a.cells[obj.Native()]
		c.path = li.Item().Cast().(*gtk.StringObject).String()
		a.bindCell(c)
	})
	f.ConnectTeardown(func(obj *coreglib.Object) {
		if c, ok := a.cells[obj.Native()]; ok {
			delete(a.roots, widgetID(c.root))
			delete(a.cells, obj.Native())
		}
	})
	return f
}

// bindCell shows the cell's Entry. A blank Metadata Field stays blank.
func (a *app) bindCell(c *cell) {
	e := a.byPath[c.path]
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

// trashSelection goes through core.Explorer.Delete, whose Trash port call
// the GIO adapter implements with g_file_trash. Permanent deletion is
// refused in the prototype.
func (a *app) trashSelection() {
	paths := a.selectedPaths()
	if len(paths) == 0 {
		a.setStatus("nothing selected")
		return
	}
	a.run("trash", func(ctx context.Context) ([]core.Entry, error) {
		return a.explorer.Delete(ctx, paths, func(string, []string) bool { return false })
	})
}

// show applies core's profile to the columns and shows the Entries in
// core's sort order. When the same Folder lists the same Entries in the same
// order (a refresh, or metadata that changed), the bound cells are updated
// in place, so selection and scroll position stay. Otherwise the model is
// replaced, keeping the selection of Entries that are still listed and, in
// the same Folder, the scroll position.
func (a *app) show(entries []core.Entry) {
	a.syncColumns()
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
	if inPlace {
		for _, c := range a.cells {
			if c.path != "" {
				a.bindCell(c)
			}
		}
	} else {
		selected := map[string]bool{}
		for _, p := range a.selectedPaths() {
			selected[p] = true
		}
		vadj := a.scroll.VAdjustment()
		scrollTo := 0.0
		if samePlace {
			scrollTo = vadj.Value()
		}
		a.splices++
		a.model.Splice(0, a.model.NItems(), paths)
		for i, p := range paths {
			if selected[p] {
				a.sel.SelectItem(uint(i), false)
			}
		}
		vadj.SetValue(scrollTo)
		// The list may clamp the value before it has laid out the new rows.
		glib.IdleAdd(func() { vadj.SetValue(scrollTo) })
	}
	a.explorer.SetSelection(a.selectedPaths())
	a.refreshNavigation()
	a.syncTree()
	a.setStatus(a.explorer.Status())
	a.refreshSummary()
	if hook := a.afterShow; hook != nil {
		a.afterShow = nil
		hook()
	}
}
