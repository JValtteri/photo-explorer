package gtkui

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// File operations (ticket 25): the window's GActions, the right-click
// GtkPopoverMenu, the inline name popover for New Folder, New File and
// Rename, and the permanent-delete confirmation, which is the only modal
// dialog. Every operation goes through core and ends in a refreshed list.

// opActions are the window actions ("win.<name>") behind the context menu,
// the toolbar buttons and the shortcuts.
var opActions = []string{"open", "new-folder", "new-file", "rename", "copy", "cut", "paste", "trash", "select-all"}

type opsUI struct {
	actions map[string]*gio.SimpleAction
	menu    *gtk.PopoverMenu
	prompt  *namePrompt
	confirm *confirmDialog
	menuAt  *gdk.Rectangle // where the context menu opened, until it closes
	afterOp func()         // smoke hook, called once after the next operation ends
}

type namePrompt struct {
	pop   *gtk.Popover
	title *gtk.Label
	entry *gtk.Entry
}

type confirmDialog struct {
	win        *gtk.Window
	text       string
	cancel, ok *gtk.Button
}

func (a *app) buildActions() {
	a.ops.actions = map[string]*gio.SimpleAction{}
	handlers := map[string]func(){
		"open":       a.openSelection,
		"new-folder": func() { a.newEntry(core.FolderKind) },
		"new-file":   func() { a.newEntry(core.FileKind) },
		"rename":     a.renameSelection,
		"copy":       func() { a.copySelection(false) },
		"cut":        func() { a.copySelection(true) },
		"paste":      a.paste,
		"trash":      a.trashSelection,
		"select-all": func() { a.sel.SelectAll() },
	}
	for _, name := range opActions {
		act := gio.NewSimpleAction(name, nil)
		run := handlers[name]
		act.ConnectActivate(func(*glib.Variant) { run() })
		a.win.AddAction(act)
		a.ops.actions[name] = act
	}
	a.win.Clipboard().ConnectChanged(a.updateActions)
	a.updateActions()
}

// updateActions enables the actions for the current selection. Paste
// follows the clipboard: it is enabled while it offers Files.
func (a *app) updateActions() {
	if a.ops.actions == nil {
		return
	}
	n := 0
	if a.sel != nil {
		n = int(a.sel.Selection().Size())
	}
	ready := a.explorer != nil
	formats := a.win.Clipboard().Formats()
	enable := map[string]bool{
		"open":       ready && n > 0,
		"new-folder": ready,
		"new-file":   ready,
		"rename":     ready && n == 1,
		"copy":       ready && n > 0,
		"cut":        ready && n > 0,
		"paste":      ready && (formats.ContainMIMEType(mimeGnomeCopiedFile) || formats.ContainMIMEType(mimeURIList)),
		"trash":      ready && n > 0,
		"select-all": ready,
	}
	for name, act := range a.ops.actions {
		act.SetEnabled(enable[name])
	}
}

func (a *app) actionEnabled(name string) bool { return a.ops.actions[name].Enabled() }

// activateAction runs a window action if it is enabled, as a menu item or
// an accelerator would.
func (a *app) activateAction(name string) {
	if a.actionEnabled(name) {
		a.ops.actions[name].Activate(nil)
	}
}

func menuItem(label, action, accel string) *gio.MenuItem {
	item := gio.NewMenuItem(label, "win."+action)
	// The accel attribute is only displayed; the key controller in
	// shell.go handles the keys.
	item.SetAttributeValue("accel", glib.NewVariantString(accel))
	return item
}

// buildContextMenu creates the right-click menu on the list. Right-click
// on a row selects it unless it is already selected (Dolphin, Nautilus);
// right-click on empty space clears the selection. The grid's right-click
// opens the same menu (grid.go). The column header keeps its column chooser
// (columns.go).
func (a *app) buildContextMenu() {
	sections := [][]*gio.MenuItem{
		{menuItem("Open", "open", "Return")},
		{menuItem("New Folder…", "new-folder", "<Control><Shift>n"), menuItem("New File…", "new-file", "<Control><Shift>f")},
		{menuItem("Rename…", "rename", "F2")},
		{menuItem("Copy", "copy", "<Control>c"), menuItem("Cut", "cut", "<Control>x"), menuItem("Paste", "paste", "<Control>v")},
		{menuItem("Move to Trash", "trash", "Delete")},
	}
	model := gio.NewMenu()
	for _, items := range sections {
		section := gio.NewMenu()
		for _, item := range items {
			section.AppendItem(item)
		}
		model.AppendSection("", section)
	}
	a.ops.menu = gtk.NewPopoverMenuFromModel(model)
	a.ops.menu.SetParent(a.view)
	a.ops.menu.SetHasArrow(false)
	a.ops.menu.SetPosition(gtk.PosBottom)
	a.ops.menu.SetHAlign(gtk.AlignStart)
	// Menu items activate before this idle runs, so New Folder/File can
	// still point their popover at the menu's position.
	a.ops.menu.ConnectClosed(func() { glib.IdleAdd(func() { a.ops.menuAt = nil }) })

	click := gtk.NewGestureClick()
	click.SetButton(gdk.BUTTON_SECONDARY)
	click.ConnectPressed(func(_ int, x, y float64) {
		if a.isHeaderAt(x, y) {
			return
		}
		click.SetState(gtk.EventSequenceClaimed)
		a.openContextMenu(x, y)
	})
	a.view.AddController(click)
}

// openContextMenu opens the menu at x, y in the shown view's coordinates.
func (a *app) openContextMenu(x, y float64) {
	if p := a.entryAt(x, y); p != "" {
		if pos, ok := a.position(p); ok && !a.sel.IsSelected(pos) {
			a.sel.SelectItem(pos, true)
		}
	} else {
		a.sel.UnselectAll()
	}
	a.focusList()
	a.updateActions()
	// The menu is parented to the shown view, so it maps over it. gtk's
	// set_parent asserts on an already-parented widget, so only re-parent
	// when the shown view changed (Unparent first, as in columns.go).
	if parent := a.ops.menu.Parent(); parent == nil || widgetID(parent) != widgetID(a.listView()) {
		a.ops.menu.Unparent()
		a.ops.menu.SetParent(a.listView())
	}
	rect := gdk.NewRectangle(int(x), int(y), 1, 1)
	a.ops.menu.SetPointingTo(&rect)
	a.ops.menuAt = &rect
	a.ops.menu.Popup()
}

// entryAt returns the Entry under x, y in the shown view, or "". The cell
// padding belongs to the row too.
func (a *app) entryAt(x, y float64) string {
	if a.gridShown() {
		return a.gridEntryAt(x, y)
	}
	for picked := a.view.Pick(x, y, gtk.PickDefault); picked != nil; {
		w := gtk.BaseWidget(picked)
		if w == nil || widgetID(w) == widgetID(a.view) {
			return ""
		}
		if c, ok := a.roots[widgetID(w)]; ok {
			return c.path
		}
		switch w.CSSName() {
		case "cell":
			if child := w.FirstChild(); child != nil {
				if c, ok := a.roots[widgetID(child)]; ok {
					return c.path
				}
			}
		case "row":
			for cellW := w.FirstChild(); cellW != nil; cellW = gtk.BaseWidget(cellW).NextSibling() {
				if child := gtk.BaseWidget(cellW).FirstChild(); child != nil {
					if c, ok := a.roots[widgetID(child)]; ok {
						return c.path
					}
				}
			}
			return ""
		}
		picked = w.Parent()
	}
	return ""
}

// gridEntryAt returns the Entry of the tile under x, y in the grid's
// coordinates, or "". A tile's root box is an ancestor of the widgets the
// pick walk returns, and a.tileRoots is keyed by it.
func (a *app) gridEntryAt(x, y float64) string {
	for picked := a.grid.Pick(x, y, gtk.PickDefault); picked != nil; {
		w := gtk.BaseWidget(picked)
		if w == nil || widgetID(w) == widgetID(a.grid) {
			return ""
		}
		if t, ok := a.tileRoots[widgetID(w)]; ok {
			return t.path
		}
		picked = w.Parent()
	}
	return ""
}

func (a *app) position(p string) (uint, bool) {
	for i := uint(0); i < a.model.NItems(); i++ {
		if a.model.String(i) == p {
			return i, true
		}
	}
	return 0, false
}

// selectAndReveal selects the listed Entries that are shown and scrolls
// the first one into view.
func (a *app) selectAndReveal(paths []string) {
	a.sel.UnselectAll()
	first := -1
	for _, p := range paths {
		if pos, ok := a.position(p); ok {
			a.sel.SelectItem(pos, false)
			if first < 0 {
				first = int(pos)
			}
		}
	}
	if first >= 0 {
		a.scrollToRow(uint(first), gtk.ListScrollFocus)
	}
}

// operate runs a core operation off the main loop. On success the list
// shows core's refreshed Entries and selected() names the Entries to
// select; on failure the list is refreshed anyway and the error goes to the
// status bar. Nothing here is modal.
func (a *app) operate(what string, action func(context.Context) ([]core.Entry, error), selected func() []string, done string) {
	// The file operation itself runs on the app's context so a location
	// switch does not abort a half-done copy or delete; the fallback Refresh
	// belongs to the Explorer and stops with it.
	explorer, ctx := a.explorer, a.exCtx
	go func() {
		entries, err := action(a.ctx)
		if err != nil {
			entries, _ = explorer.Refresh(ctx)
		}
		glib.IdleAdd(func() {
			if explorer != a.explorer {
				return
			}
			if entries != nil {
				a.show(entries)
			}
			switch {
			case errors.Is(err, core.ErrDeleteCancelled):
				a.setStatus("deletion cancelled")
			case err != nil:
				a.setStatus(what + ": " + err.Error())
			default:
				if selected != nil {
					a.selectAndReveal(selected())
				}
				a.setStatus(done)
			}
			if a.ops.prompt == nil || !a.ops.prompt.pop.Visible() {
				a.focusList()
			}
			if hook := a.ops.afterOp; hook != nil {
				a.ops.afterOp = nil
				hook()
			}
		})
	}()
}

// openSelection opens one selected Entry like a double-click. With several,
// it opens every selected File in its default application.
func (a *app) openSelection() {
	paths := a.selectedPaths()
	if len(paths) == 1 {
		if pos, ok := a.position(paths[0]); ok {
			a.activate(pos)
		}
		return
	}
	files := 0
	for _, p := range paths {
		if a.byPath[p].Kind != core.FolderKind {
			a.launch(p)
			files++
		}
	}
	if files < len(paths) {
		a.setStatus(fmt.Sprintf("opened %d Files; Folders open one at a time", files))
	}
}

func (a *app) newEntry(kind core.Kind) {
	title, verb := "New Folder", "created Folder "
	if kind == core.FileKind {
		title, verb = "New File", "created File "
	}
	folder := a.explorer.CurrentFolder()
	a.promptName(title, "", -1, a.newEntryRect(), func(name string) {
		create := a.explorer.CreateFolder
		if kind == core.FileKind {
			create = a.explorer.CreateFile
		}
		a.operate(strings.ToLower(title), func(ctx context.Context) ([]core.Entry, error) { return create(ctx, name) },
			func() []string { return []string{path.Join(folder, name)} }, verb+name)
	})
}

// newEntryRect points the popover at the context menu's position when the
// menu started the operation, otherwise below the header at the left.
func (a *app) newEntryRect() gdk.Rectangle {
	if a.ops.menuAt != nil {
		return *a.ops.menuAt
	}
	if a.gridShown() {
		return gdk.NewRectangle(24, 4, 1, 1)
	}
	header := gtk.BaseWidget(a.view.FirstChild())
	return gdk.NewRectangle(24, header.Height()+4, 1, 1)
}

func (a *app) renameSelection() {
	paths := a.selectedPaths()
	if len(paths) != 1 {
		a.setStatus("select one Entry to rename")
		return
	}
	e := a.byPath[paths[0]]
	folder := a.explorer.CurrentFolder()
	// Select the name without its extension, as Dolphin and Nautilus do.
	a.promptName("Rename", e.Name, stemLength(e), a.nameCellRect(e.Path), func(name string) {
		if name == e.Name {
			return
		}
		a.operate("rename", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Rename(ctx, e.Path, name) },
			func() []string { return []string{path.Join(folder, name)} }, "renamed "+e.Name+" to "+name)
	})
}

// stemLength is the length in characters of a File name without its last
// extension, or -1 to select the whole name.
func stemLength(e core.Entry) int {
	i := strings.LastIndexByte(e.Name, '.')
	if e.Kind == core.FolderKind || i <= 0 {
		return -1
	}
	return len([]rune(e.Name[:i]))
}

// nameCellRect is the Name cell (or the grid tile) of p in the shown
// view's coordinates, when it is in view.
func (a *app) nameCellRect(p string) gdk.Rectangle {
	if a.gridShown() {
		for _, t := range a.tiles {
			if t.path != p || !t.root.Mapped() {
				continue
			}
			if x, y, ok := t.root.TranslateCoordinates(a.grid, 0, 0); ok && y >= 0 && y < float64(a.grid.Height()) {
				return gdk.NewRectangle(int(x), int(y), t.root.Width(), t.root.Height())
			}
		}
		return a.newEntryRect()
	}
	for _, c := range a.cells {
		if c.path != p || c.field != core.NameField || !gtk.BaseWidget(c.root).Mapped() {
			continue
		}
		root := gtk.BaseWidget(c.root)
		if x, y, ok := root.TranslateCoordinates(a.view, 0, 0); ok && y >= 0 && y < float64(a.view.Height()) {
			return gdk.NewRectangle(int(x), int(y), root.Width(), root.Height())
		}
	}
	return a.newEntryRect()
}

// promptName shows a small popover with a name field holding initial, of
// which the first selectTo characters are selected (-1: all). Enter
// commits, Escape or a click elsewhere cancels. Nothing else is blocked.
func (a *app) promptName(title, initial string, selectTo int, at gdk.Rectangle, commit func(string)) {
	a.closePrompt()
	p := &namePrompt{pop: gtk.NewPopover(), title: gtk.NewLabel(title), entry: gtk.NewEntry()}
	p.title.SetXAlign(0)
	p.title.AddCSSClass("heading")
	p.entry.SetText(initial)
	p.entry.SetWidthChars(32)
	button := gtk.NewButtonWithLabel(map[bool]string{true: "Rename", false: "Create"}[title == "Rename"])
	button.AddCSSClass("suggested-action")
	submit := func() {
		name := strings.TrimSpace(p.entry.Text())
		p.pop.Popdown()
		if name != "" {
			commit(name)
		}
	}
	p.entry.ConnectActivate(submit)
	button.ConnectClicked(submit)
	row := gtk.NewBox(gtk.OrientationHorizontal, 6)
	row.Append(p.entry)
	row.Append(button)
	box := gtk.NewBox(gtk.OrientationVertical, 6)
	box.Append(p.title)
	box.Append(row)
	p.pop.SetChild(box)
	p.pop.SetParent(a.listView())
	p.pop.SetPointingTo(&at)
	p.pop.SetPosition(gtk.PosBottom)
	p.pop.ConnectClosed(func() {
		glib.IdleAdd(func() {
			if a.ops.prompt == p {
				a.closePrompt()
				a.focusList()
			}
		})
	})
	a.ops.prompt = p
	p.pop.Popup()
	// Focus once the popover is mapped. Focusing selects the whole text,
	// also when the popover's surface gets keyboard focus later, so the
	// stem is selected again on the first focus-in.
	selectStem := func() {
		if selectTo >= 0 {
			p.entry.SelectRegion(0, selectTo)
		}
	}
	focus := gtk.NewEventControllerFocus()
	once := false
	focus.ConnectEnter(func() {
		if !once {
			once = true
			glib.IdleAdd(selectStem)
		}
	})
	p.entry.AddController(focus)
	glib.IdleAdd(func() {
		p.entry.GrabFocus()
		selectStem()
	})
}

func (a *app) closePrompt() {
	if p := a.ops.prompt; p != nil {
		a.ops.prompt = nil
		p.pop.Popdown()
		p.pop.Unparent()
	}
}

// trashSelection sends the selection to the trash through core. Entries
// that cannot be trashed are deleted permanently only after the modal
// confirmation. Afterwards the row that took the first removed row's place
// is selected.
func (a *app) trashSelection() {
	paths := a.selectedPaths()
	if len(paths) == 0 {
		a.setStatus("nothing selected")
		return
	}
	first, _ := a.position(paths[0])
	a.operate("trash", func(ctx context.Context) ([]core.Entry, error) {
		return a.explorer.Delete(ctx, paths, a.confirmPermanentDelete)
	}, func() []string {
		if n := uint(len(a.entries)); n > 0 {
			return []string{a.entries[min(first, n-1)].Path}
		}
		return nil
	}, fmt.Sprintf("deleted %d Entries", len(paths)))
}

// confirmPermanentDelete is core's DeleteConfirmation. Core calls it from
// the operation's goroutine, which waits for the answer.
func (a *app) confirmPermanentDelete(warning string, paths []string) bool {
	answer := make(chan bool, 1)
	glib.IdleAdd(func() { a.showDeleteConfirmation(warning, paths, answer) })
	return <-answer
}

// showDeleteConfirmation is the app's only modal dialog. Cancel is the
// default; closing the window or Escape also cancels.
func (a *app) showDeleteConfirmation(warning string, paths []string, answer chan<- bool) {
	names := make([]string, 0, len(paths))
	for i, p := range paths {
		if i == 8 {
			names = append(names, fmt.Sprintf("… and %d more", len(paths)-i))
			break
		}
		names = append(names, path.Base(p))
	}
	d := &confirmDialog{win: gtk.NewWindow(), text: warning + "\n\n" + strings.Join(names, "\n")}
	d.win.SetTitle("Delete permanently?")
	d.win.SetModal(true)
	d.win.SetTransientFor(&a.win.Window)
	d.win.SetResizable(false)
	answered := false
	reply := func(ok bool) {
		if answered {
			return
		}
		answered = true
		answer <- ok
		if a.ops.confirm == d {
			a.ops.confirm = nil
		}
		d.win.Destroy()
	}

	label := gtk.NewLabel(d.text)
	label.SetWrap(true)
	label.SetMaxWidthChars(50)
	label.SetXAlign(0)
	d.cancel = gtk.NewButtonWithLabel("Cancel")
	d.ok = gtk.NewButtonWithLabel("Delete Permanently")
	d.ok.AddCSSClass("destructive-action")
	d.cancel.ConnectClicked(func() { reply(false) })
	d.ok.ConnectClicked(func() { reply(true) })
	buttons := gtk.NewBox(gtk.OrientationHorizontal, 6)
	buttons.SetHAlign(gtk.AlignEnd)
	buttons.Append(d.cancel)
	buttons.Append(d.ok)
	box := gtk.NewBox(gtk.OrientationVertical, 12)
	for _, m := range []func(int){box.SetMarginTop, box.SetMarginBottom, box.SetMarginStart, box.SetMarginEnd} {
		m(16)
	}
	box.Append(label)
	box.Append(buttons)
	d.win.SetChild(box)
	d.win.SetDefaultWidget(d.cancel)
	d.win.ConnectCloseRequest(func() bool { reply(false); return false })
	esc := gtk.NewEventControllerKey()
	esc.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		if keyval == gdk.KEY_Escape {
			reply(false)
			return true
		}
		return false
	})
	d.win.AddController(esc)
	a.ops.confirm = d
	d.win.Present()
	d.cancel.GrabFocus()
}
