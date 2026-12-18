package gtkui

import (
	"context"
	"log"
	"path"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// dragSource drags the selection, or just the Entry whose path fn reports
// when it is not selected, as a file list. A list cell and a grid tile both
// drag through it.
func (a *app) dragSource(path func() string) *gtk.DragSource {
	src := gtk.NewDragSource()
	src.SetActions(gdk.ActionCopy | gdk.ActionMove)
	src.ConnectPrepare(func(_, _ float64) *gdk.ContentProvider {
		paths := a.dragPaths(path())
		if len(paths) == 0 {
			return nil
		}
		log.Printf("drag-out start: %d Entries", len(paths))
		return a.fileProvider(paths, false, false)
	})
	src.ConnectDragEnd(func(drag gdk.Dragger, _ bool) {
		log.Printf("drag-out end: action=%v", gdk.BaseDrag(drag).SelectedAction())
		a.run("refresh", a.explorer.Refresh)
	})
	return src
}

// dropZone describes one view's single drop target: rowAt finds the Folder
// row under the pointer, highlight marks it during the drag, and fallback
// sends drops that miss every Folder row into the current Folder.
type dropZone struct {
	rowAt     func(x, y float64) string
	highlight func(folder string)
	fallback  bool
}

// dropTarget accepts GdkFileList drops anywhere in a view. A drop onto a
// Folder row goes into that Folder; anything else (empty space, a File row,
// the header) goes into the current Folder if the zone falls back, and is
// refused otherwise.
func (a *app) dropTarget(z dropZone) *gtk.DropTarget {
	dt := gtk.NewDropTarget(gdk.GTypeFileList, gdk.ActionCopy|gdk.ActionMove)
	dt.ConnectAccept(func(drop gdk.Dropper) bool {
		return gdk.BaseDrop(drop).Formats().ContainGType(gdk.GTypeFileList)
	})
	destAt := func(x, y float64) string {
		dest := z.rowAt(x, y)
		if dest == "" && z.fallback {
			dest = a.explorer.CurrentFolder()
		}
		return dest
	}
	choose := func(x, y float64) gdk.DragAction {
		z.highlight(z.rowAt(x, y))
		if destAt(x, y) == "" {
			return 0
		}
		action, _ := a.dropAction(dt)
		return action
	}
	dt.ConnectEnter(choose)
	dt.ConnectMotion(choose)
	dt.ConnectLeave(func() { z.highlight("") })
	dt.ConnectDrop(func(v *coreglib.Value, x, y float64) bool {
		z.highlight("")
		dest := destAt(x, y)
		files, ok := v.GoValue().(*gdk.FileList)
		if !ok || dest == "" {
			return false
		}
		action, internal := a.dropAction(dt)
		var paths []string
		for _, f := range files.Files() {
			if p := a.fs.pathOf(f); p != dest {
				paths = append(paths, p)
			}
		}
		log.Printf("drop: %d Entries -> %s internal=%v action=%v offered=%v", len(paths), dest, internal, action,
			gdk.BaseDrop(dt.CurrentDrop()).Actions())
		if len(paths) == 0 || action == 0 || (internal && dest == a.explorer.CurrentFolder() && action == gdk.ActionMove) {
			return false
		}
		a.treeDirty[dest] = true
		for _, p := range paths {
			a.treeDirty[path.Dir(p)] = true
		}
		intent := core.DropIntent{SourcePaths: paths, Destination: dest, Copy: action == gdk.ActionCopy, External: !internal}
		a.run("drop", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Drop(ctx, intent) })
		return true
	})
	return dt
}

// folderRowAt returns the Folder whose row is under (x, y) in the scrolled
// window's coordinates, or "" if the point is not on a Folder row.
func (a *app) folderRowAt(x, y float64) string {
	picked := a.scroll.Pick(x, y, gtk.PickDefault)
	for picked != nil {
		w := gtk.BaseWidget(picked)
		if w == nil || widgetID(w) == widgetID(a.scroll) {
			return ""
		}
		if c, ok := a.roots[widgetID(w)]; ok {
			if e, ok := a.byPath[c.path]; ok && e.Kind == core.FolderKind {
				return e.Path
			}
			return ""
		}
		picked = w.Parent()
	}
	return ""
}

// folderGridAt returns the Folder whose tile is under (x, y) in the grid's
// scrolled window's coordinates, or "" if the point is not on a Folder tile.
// A tile's root box is an ancestor of the widgets the pick walk returns.
func (a *app) folderGridAt(x, y float64) string {
	for picked := a.gridScroll.Pick(x, y, gtk.PickDefault); picked != nil; {
		w := gtk.BaseWidget(picked)
		if w == nil || widgetID(w) == widgetID(a.gridScroll) {
			return ""
		}
		if t, ok := a.tileRoots[widgetID(w)]; ok {
			if e, ok := a.byPath[t.path]; ok && e.Kind == core.FolderKind {
				return e.Path
			}
			return ""
		}
		picked = w.Parent()
	}
	return ""
}

// setDropRow highlights the cells and tiles of the Folder under a drag.
func (a *app) setDropRow(path string) {
	if path == a.dropRow {
		return
	}
	for _, c := range a.cells {
		switch c.path {
		case a.dropRow:
			gtk.BaseWidget(c.root).RemoveCSSClass("drop-row")
		case path:
			gtk.BaseWidget(c.root).AddCSSClass("drop-row")
		}
	}
	for _, t := range a.tiles {
		switch t.path {
		case a.dropRow:
			gtk.BaseWidget(t.root).RemoveCSSClass("drop-row")
		case path:
			gtk.BaseWidget(t.root).AddCSSClass("drop-row")
		}
	}
	a.dropRow = path
}

// dropAction picks the action from what the drop negotiated. Modifier state
// is not read: during a Wayland drag GTK does not see the keyboard, but the
// compositor already narrows the offered actions (Ctrl -> Copy).
func (a *app) dropAction(dt *gtk.DropTarget) (gdk.DragAction, bool) {
	d := dt.CurrentDrop()
	if d == nil {
		return 0, false
	}
	drop := gdk.BaseDrop(d)
	internal := drop.Drag() != nil
	return chooseDropAction(drop.Actions(), internal), internal
}

// chooseDropAction: a single offered action wins; when both Copy and Move
// are open, an internal drag moves and an external one copies.
func chooseDropAction(offered gdk.DragAction, internal bool) gdk.DragAction {
	canCopy, canMove := offered&gdk.ActionCopy != 0, offered&gdk.ActionMove != 0
	switch {
	case canCopy && canMove && internal:
		return gdk.ActionMove
	case canCopy:
		return gdk.ActionCopy
	case canMove:
		return gdk.ActionMove
	}
	return 0
}

func (a *app) dragPaths(row string) []string {
	selected := a.selectedPaths()
	for _, p := range selected {
		if p == row {
			return selected
		}
	}
	if row == "" {
		return nil
	}
	return []string{row}
}
