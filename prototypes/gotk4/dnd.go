package main

import (
	"context"
	"log"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// dragSource drags the selection, or just the cell's Entry when it is not
// selected, as a file list.
func (a *app) dragSource(c *cell) *gtk.DragSource {
	src := gtk.NewDragSource()
	src.SetActions(gdk.ActionCopy | gdk.ActionMove)
	src.ConnectPrepare(func(_, _ float64) *gdk.ContentProvider {
		paths := a.dragPaths(c.path)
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

// dropTarget accepts GdkFileList drops anywhere in the list. A drop onto a
// Folder row goes into that Folder; anything else (empty space, a File row,
// the header) goes into the current Folder.
func (a *app) dropTarget() *gtk.DropTarget {
	dt := gtk.NewDropTarget(gdk.GTypeFileList, gdk.ActionCopy|gdk.ActionMove)
	dt.ConnectAccept(func(drop gdk.Dropper) bool {
		return gdk.BaseDrop(drop).Formats().ContainGType(gdk.GTypeFileList)
	})
	choose := func(x, y float64) gdk.DragAction {
		a.setDropRow(a.folderRowAt(x, y))
		action, _ := a.dropAction(dt)
		return action
	}
	dt.ConnectEnter(choose)
	dt.ConnectMotion(choose)
	dt.ConnectLeave(func() { a.setDropRow("") })
	dt.ConnectDrop(func(v *coreglib.Value, x, y float64) bool {
		a.setDropRow("")
		dest := a.folderRowAt(x, y)
		if dest == "" {
			dest = a.explorer.CurrentFolder()
		}
		files, ok := v.GoValue().(*gdk.FileList)
		if !ok {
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

// setDropRow highlights the cells of the Folder row under the pointer.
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
