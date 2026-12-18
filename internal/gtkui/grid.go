package gtkui

import (
	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// The grid view (ticket 44) is a GtkGridView on the detail list's model and
// selection, so the two views always agree on order and selection. Only one
// is shown at a time; a stack swaps them and the choice holds for the
// session. Tiles show the Entry's icon and Name; a Photo's tile shows its
// thumbnail once loaded (thumbs.go).

const (
	viewList = "list"
	viewGrid = "grid"
)

// tile is one bound grid item.
type tile struct {
	root  *gtk.Box
	icon  *gtk.Image
	label *gtk.Label
	path  string
	thumb bool // icon shows a thumbnail
}

// buildViews stacks the detail list (its scrolled window) and the grid.
func (a *app) buildViews(list gtk.Widgetter) gtk.Widgetter {
	a.tiles = map[uintptr]*tile{}
	a.tileRoots = map[uintptr]*tile{}
	a.grid = gtk.NewGridView(nil, &a.tileFactory().ListItemFactory)
	a.grid.SetMaxColumns(64)
	a.grid.SetEnableRubberband(true)
	a.grid.ConnectActivate(a.activate)
	a.grid.AddController(a.listKeys())
	// Right-click opens the same context menu as the list's (ops.go); the
	// grid has no header to skip.
	click := gtk.NewGestureClick()
	click.SetButton(gdk.BUTTON_SECONDARY)
	click.ConnectPressed(func(_ int, x, y float64) {
		click.SetState(gtk.EventSequenceClaimed)
		a.openContextMenu(x, y)
	})
	a.grid.AddController(click)
	a.gridScroll = gtk.NewScrolledWindow()
	a.gridScroll.SetVExpand(true)
	a.gridScroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	a.gridScroll.SetChild(a.grid)
	// One drop target for the whole grid, as for the list (dnd.go).
	a.gridScroll.AddController(a.dropTarget(dropZone{rowAt: a.folderGridAt, highlight: a.setDropRow, fallback: true}))

	a.views = gtk.NewStack()
	a.views.SetVExpand(true)
	a.views.AddNamed(list, viewList)
	a.views.AddNamed(a.gridScroll, viewGrid)
	a.views.SetVisibleChildName(viewList)
	return a.views
}

// buildViewToggle is the toolbar's pair of view buttons.
func (a *app) buildViewToggle() gtk.Widgetter {
	a.listToggle = gtk.NewToggleButton()
	a.listToggle.SetIconName("view-list-symbolic")
	a.listToggle.SetTooltipText("Details (Ctrl+1)")
	a.listToggle.AddCSSClass("flat")
	a.listToggle.SetActive(true)
	a.gridToggle = gtk.NewToggleButton()
	a.gridToggle.SetIconName("view-grid-symbolic")
	a.gridToggle.SetTooltipText("Thumbnails (Ctrl+2)")
	a.gridToggle.AddCSSClass("flat")
	a.gridToggle.SetGroup(a.listToggle)
	a.listToggle.ConnectToggled(func() {
		if a.listToggle.Active() {
			a.setGridView(false)
		}
	})
	a.gridToggle.ConnectToggled(func() {
		if a.gridToggle.Active() {
			a.setGridView(true)
		}
	})
	box := gtk.NewBox(gtk.OrientationHorizontal, 0)
	box.AddCSSClass("linked")
	box.Append(a.listToggle)
	box.Append(a.gridToggle)
	return box
}

func (a *app) gridShown() bool { return a.views.VisibleChildName() == viewGrid }

// setGridView shows the grid or the detail list. The grid has the shared
// model only while it is shown, so a hidden grid binds no tiles. The
// keyboard focus follows when it was in the old view, and the first
// selected Entry is scrolled into view.
func (a *app) setGridView(grid bool) {
	if grid == a.gridShown() {
		return
	}
	hadFocus := a.listHasFocus()
	a.closePrompt() // parented to the view being hidden
	if grid {
		a.grid.SetModel(a.sel)
		a.views.SetVisibleChildName(viewGrid)
	} else {
		a.views.SetVisibleChildName(viewList)
		a.grid.SetModel(nil)
		a.thumbs.queue.cancelAll()
	}
	a.gridToggle.SetActive(grid)
	a.listToggle.SetActive(!grid)
	if bits := a.sel.Selection(); bits.Size() > 0 {
		flags := gtk.ListScrollNone
		if hadFocus {
			flags = gtk.ListScrollFocus
		}
		a.scrollToRow(bits.Minimum(), flags)
	}
	if hadFocus {
		a.focusList()
	}
}

// listView is the shown view of the listing: the ColumnView or the grid.
func (a *app) listView() *gtk.Widget {
	if a.gridShown() {
		return gtk.BaseWidget(a.grid)
	}
	return gtk.BaseWidget(a.view)
}

// listScroll is the scrolled window of the shown view.
func (a *app) listScroll() *gtk.ScrolledWindow {
	if a.gridShown() {
		return a.gridScroll
	}
	return a.scroll
}

// focusList gives the keyboard focus to the shown view.
func (a *app) focusList() bool { return a.listView().GrabFocus() }

// scrollToRow scrolls the shown view to pos.
func (a *app) scrollToRow(pos uint, flags gtk.ListScrollFlags) {
	if a.gridShown() {
		a.grid.ScrollTo(pos, flags, nil)
		return
	}
	a.view.ScrollTo(pos, nil, flags, nil)
}

func (a *app) tileFactory() *gtk.SignalListItemFactory {
	f := gtk.NewSignalListItemFactory()
	f.ConnectSetup(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		t := &tile{root: gtk.NewBox(gtk.OrientationVertical, 4), icon: gtk.NewImage(), label: gtk.NewLabel("")}
		t.icon.SetPixelSize(gridThumbSize)
		t.label.SetWrap(true)
		t.label.SetWrapMode(2) // PANGO_WRAP_WORD_CHAR
		t.label.SetLines(2)
		t.label.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		t.label.SetJustify(gtk.JustifyCenter)
		t.label.SetWidthChars(12)
		t.label.SetMaxWidthChars(12)
		t.root.Append(t.icon)
		t.root.Append(t.label)
		t.root.AddCSSClass("tile")
		a.tiles[obj.Native()] = t
		a.tileRoots[widgetID(t.root)] = t
		t.root.AddController(a.dragSource(func() string { return t.path }))
		li.SetChild(t.root)
	})
	f.ConnectBind(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		t := a.tiles[obj.Native()]
		t.path = li.Item().Cast().(*gtk.StringObject).String()
		a.bindTile(t)
	})
	f.ConnectUnbind(func(obj *coreglib.Object) {
		if t, ok := a.tiles[obj.Native()]; ok {
			a.thumbs.queue.drop(t.path)
			t.path = ""
		}
	})
	f.ConnectTeardown(func(obj *coreglib.Object) {
		if t, ok := a.tiles[obj.Native()]; ok {
			delete(a.tileRoots, widgetID(t.root))
		}
		delete(a.tiles, obj.Native())
	})
	return f
}

// bindTile shows the tile's Entry: a Photo's thumbnail when it is loaded,
// otherwise the Entry's icon.
func (a *app) bindTile(t *tile) {
	e, ok := a.byPath[t.path]
	if !ok {
		t.path = ""
	}
	t.label.SetText(e.Name)
	t.root.SetTooltipText(e.Name)
	if tex := a.thumbFor(e); tex != nil {
		t.icon.SetFromPaintable(tex)
		t.thumb = true
	} else {
		t.icon.SetFromGIcon(a.entryIcon(e))
		t.thumb = false
	}
	if t.path != "" && t.path == a.dropRow {
		t.root.AddCSSClass("drop-row")
	} else {
		t.root.RemoveCSSClass("drop-row")
	}
}
