// Command gotk4 is a throwaway GTK4 prototype for ticket 17. It drives the
// unchanged internal/core Explorer through a GIO-backed FileSystem adapter
// and tests ColumnView, drag and drop, the file clipboard, g_file_trash and
// GVfs locations. Run with a Folder path or a GVfs URI as the argument.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"unsafe"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

var columns = []core.MetadataField{
	core.NameField, core.TypeField, core.SizeField, core.ModifiedField,
	core.OwnerField, core.PermissionsField,
}

// listCell covers *gtk.ListItem and *gtk.ColumnViewCell. GTK >= 4.12 hands
// ColumnView factories a GtkColumnViewCell (a C subclass of GtkListItem),
// which gotk4 wraps as an unrelated Go type.
type listCell interface {
	Item() *coreglib.Object
	SetChild(gtk.Widgetter)
}

type cell struct {
	label *gtk.Label
	path  string
}

type app struct {
	ctx      context.Context
	gapp     *gtk.Application
	fs       *gioFS
	explorer *core.Explorer

	win      *gtk.ApplicationWindow
	location *gtk.Entry
	status   *gtk.Label
	model    *gtk.StringList
	sel      *gtk.MultiSelection
	view     *gtk.ColumnView
	cols     map[core.MetadataField]*gtk.ColumnViewColumn

	raw     []core.Entry // as listed by core
	entries []core.Entry // in display order
	byPath  map[string]core.Entry
	sort    core.SortState
	cells   map[uintptr]*cell // by list item
	labels  map[uintptr]*cell // by label widget, for drop hit-testing
	scroll  *gtk.ScrolledWindow
	dropRow string // Folder row highlighted during a drag, or ""

	smoke        bool
	smokeStarted bool
	exitCode     int
}

func main() {
	smoke := flag.Bool("smoke", false, "run automated checks against the live window, then quit")
	flag.Parse()
	start := flag.Arg(0)
	if start == "" {
		start, _ = os.UserHomeDir()
	}

	a := &app{ctx: context.Background(), byPath: map[string]core.Entry{}, cells: map[uintptr]*cell{}, labels: map[uintptr]*cell{}, smoke: *smoke}
	a.gapp = gtk.NewApplication("io.github.jvaltteri.PhotoExplorerGtkProto", gio.ApplicationNonUnique)
	a.gapp.ConnectActivate(func() {
		a.build()
		a.openLocation(start)
	})
	if code := a.gapp.Run([]string{os.Args[0]}); code != 0 {
		os.Exit(code)
	}
	os.Exit(a.exitCode)
}

func (a *app) build() {
	a.win = gtk.NewApplicationWindow(a.gapp)
	a.win.SetTitle("Photo Explorer — GTK4 prototype")
	a.win.SetDefaultSize(1000, 650)

	bar := gtk.NewBox(gtk.OrientationHorizontal, 4)
	up := gtk.NewButtonWithLabel("Up")
	up.ConnectClicked(func() { a.run("up", a.explorer.Up) })
	a.location = gtk.NewEntry()
	a.location.SetHExpand(true)
	a.location.ConnectActivate(func() { a.openLocation(a.location.Text()) })
	refresh := gtk.NewButtonWithLabel("Refresh")
	refresh.ConnectClicked(func() { a.run("refresh", a.explorer.Refresh) })
	cp := gtk.NewButtonWithLabel("Copy")
	cp.ConnectClicked(func() { a.copySelection(false) })
	cut := gtk.NewButtonWithLabel("Cut")
	cut.ConnectClicked(func() { a.copySelection(true) })
	paste := gtk.NewButtonWithLabel("Paste")
	paste.ConnectClicked(a.paste)
	trash := gtk.NewButtonWithLabel("Trash")
	trash.ConnectClicked(a.trashSelection)
	for _, w := range []gtk.Widgetter{up, a.location, refresh, cp, cut, paste, trash} {
		bar.Append(w)
	}

	a.model = gtk.NewStringList(nil)
	a.sel = gtk.NewMultiSelection(a.model)
	a.view = gtk.NewColumnView(a.sel)
	a.view.SetShowColumnSeparators(true)
	a.cols = map[core.MetadataField]*gtk.ColumnViewColumn{}
	for _, field := range columns {
		col := gtk.NewColumnViewColumn(string(field), &a.cellFactory(field).ListItemFactory)
		col.SetResizable(true)
		if field == core.NameField {
			col.SetExpand(true)
		}
		// A no-op sorter only makes the header clickable and shows the
		// arrow; the order itself comes from core.SortEntries.
		col.SetSorter(&gtk.NewCustomSorter(func(_, _ unsafe.Pointer) int { return 0 }).Sorter)
		a.cols[field] = col
		a.view.AppendColumn(col)
	}
	a.view.Sorter().ConnectChanged(func(gtk.SorterChange) { a.onSortChanged() })
	a.view.ConnectActivate(func(pos uint) {
		e := a.byPath[a.model.String(pos)]
		if e.Kind == core.FolderKind {
			a.run("open", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Navigate(ctx, e.Path) })
		}
	})

	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool {
		ctrl := state&gdk.ControlMask != 0
		switch {
		case ctrl && keyval == gdk.KEY_c:
			a.copySelection(false)
		case ctrl && keyval == gdk.KEY_x:
			a.copySelection(true)
		case ctrl && keyval == gdk.KEY_v:
			a.paste()
		case keyval == gdk.KEY_Delete:
			a.trashSelection()
		case keyval == gdk.KEY_BackSpace:
			a.run("up", a.explorer.Up)
		case keyval == gdk.KEY_F5:
			a.run("refresh", a.explorer.Refresh)
		default:
			return false
		}
		return true
	})
	a.view.AddController(keys)

	scroll := gtk.NewScrolledWindow()
	scroll.SetVExpand(true)
	scroll.SetChild(a.view)
	a.scroll = scroll
	// One drop target for the whole list. Per-cell targets nested inside a
	// list-wide one made GTK 4.18 on Wayland lose track of the current drop
	// (gtk_drop_target_handle_event assertions) and drops never arrived.
	scroll.AddController(a.dropTarget())

	css := gtk.NewCSSProvider()
	css.LoadFromData("label.drop-row { background-color: alpha(@theme_selected_bg_color, 0.35); }")
	gtk.StyleContextAddProviderForDisplay(a.win.Widget.Display(), css, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)

	a.status = gtk.NewLabel("")
	a.status.SetXAlign(0)

	box := gtk.NewBox(gtk.OrientationVertical, 4)
	box.Append(bar)
	box.Append(scroll)
	box.Append(a.status)
	a.win.SetChild(box)
	a.win.Present()
}

// cellFactory builds one column's cells. Every cell is a drag source; the
// single list-wide drop target finds the cell under the pointer by label.
func (a *app) cellFactory(field core.MetadataField) *gtk.SignalListItemFactory {
	f := gtk.NewSignalListItemFactory()
	f.ConnectSetup(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := &cell{label: gtk.NewLabel("")}
		c.label.SetXAlign(0)
		c.label.SetHExpand(true)
		c.label.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		a.cells[obj.Native()] = c
		a.labels[widgetID(c.label)] = c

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
		c.label.AddController(src)
		li.SetChild(c.label)
	})
	f.ConnectBind(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := a.cells[obj.Native()]
		c.path = li.Item().Cast().(*gtk.StringObject).String()
		e := a.byPath[c.path]
		text := e.Metadata.FieldText(field)
		if field == core.NameField && e.Kind == core.FolderKind {
			text += "/"
		}
		c.label.SetText(text)
		if c.path != "" && c.path == a.dropRow {
			c.label.AddCSSClass("drop-row")
		} else {
			c.label.RemoveCSSClass("drop-row")
		}
	})
	return f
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
		if c, ok := a.labels[widgetID(w)]; ok {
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
			c.label.RemoveCSSClass("drop-row")
		case path:
			c.label.AddCSSClass("drop-row")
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

func (a *app) selectedPaths() []string {
	bits := a.sel.Selection()
	paths := make([]string, 0, bits.Size())
	for i := uint64(0); i < bits.Size(); i++ {
		paths = append(paths, a.model.String(bits.Nth(uint(i))))
	}
	return paths
}

// fileProvider offers Entries as text/uri-list (Nautilus, Dolphin, drops),
// x-special/gnome-copied-files (GNOME-family clipboard), the KDE cut marker
// and plain text.
func (a *app) fileProvider(paths []string, cut, clipboard bool) *gdk.ContentProvider {
	uris := make([]string, len(paths))
	for i, p := range paths {
		uris[i] = a.fs.URI(p)
	}
	bytes := func(mime, data string) *gdk.ContentProvider {
		return gdk.NewContentProviderForBytes(mime, glib.NewBytesWithGo([]byte(data)))
	}
	providers := []*gdk.ContentProvider{bytes(mimeURIList, formatURIList(uris))}
	if clipboard {
		providers = append(providers, bytes(mimeGnomeCopiedFile, formatGnomeCopiedFiles(cut, uris)))
		kde := "0"
		if cut {
			kde = "1"
		}
		providers = append(providers, bytes(mimeKDECut, kde))
	}
	providers = append(providers, bytes(mimeTextPlain, strings.Join(paths, "\n")))
	return gdk.NewContentProviderUnion(providers)
}

func (a *app) copySelection(cut bool) {
	paths := a.selectedPaths()
	if len(paths) == 0 {
		a.setStatus("nothing selected")
		return
	}
	a.win.Clipboard().SetContent(a.fileProvider(paths, cut, true))
	verb := "copied"
	if cut {
		verb = "cut"
	}
	a.setStatus(fmt.Sprintf("%s %d Entries to the clipboard", verb, len(paths)))
}

// paste reads the clipboard in the richest format offered, then copies (or
// moves, for a cut) the Files into the current Folder.
func (a *app) paste() {
	a.readClipboard(func(cut bool, uris []string, err error) {
		if err != nil {
			a.setStatus("paste: " + err.Error())
			return
		}
		paths := make([]string, len(uris))
		for i, u := range uris {
			paths[i] = a.fs.pathOf(gio.NewFileForURI(u))
		}
		dest := a.explorer.CurrentFolder()
		log.Printf("paste: cut=%v %d Entries -> %s", cut, len(paths), dest)
		if cut {
			a.run("paste", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Move(ctx, paths, dest) })
			a.win.Clipboard().SetText("")
			return
		}
		a.run("paste", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Copy(ctx, paths, dest) })
	})
}

// readClipboard calls done on the main thread.
func (a *app) readClipboard(done func(cut bool, uris []string, err error)) {
	cb := a.win.Clipboard()
	formats := cb.Formats()
	log.Printf("clipboard formats: %s", formats.String())
	var mime string
	for _, m := range []string{mimeGnomeCopiedFile, mimeURIList} {
		if formats.ContainMIMEType(m) {
			mime = m
			break
		}
	}
	if mime == "" {
		done(false, nil, fmt.Errorf("clipboard holds no Files (%s)", formats.String()))
		return
	}
	kdeCut := formats.ContainMIMEType(mimeKDECut)
	cb.ReadAsync(a.ctx, []string{mime}, 0, func(res gio.AsyncResulter) {
		_, stream, err := cb.ReadFinish(res)
		if err != nil {
			done(false, nil, err)
			return
		}
		// The read runs off the main loop: for a local clipboard GTK writes
		// the other end of this pipe from the main loop.
		go func() {
			data, err := readStream(stream)
			glib.IdleAdd(func() {
				if err != nil {
					done(false, nil, err)
					return
				}
				if mime == mimeGnomeCopiedFile {
					cut, uris, err := parseGnomeCopiedFiles(data)
					done(cut, uris, err)
					return
				}
				if !kdeCut {
					done(false, parseURIList(data), nil)
					return
				}
				a.readKDECut(cb, func(cut bool) { done(cut, parseURIList(data), nil) })
			})
		}()
	})
}

func (a *app) readKDECut(cb *gdk.Clipboard, done func(cut bool)) {
	cb.ReadAsync(a.ctx, []string{mimeKDECut}, 0, func(res gio.AsyncResulter) {
		_, stream, err := cb.ReadFinish(res)
		if err != nil {
			done(false)
			return
		}
		go func() {
			data, _ := readStream(stream)
			glib.IdleAdd(func() { done(strings.HasPrefix(data, "1")) })
		}()
	})
}

func readStream(stream gio.InputStreamer) (string, error) {
	in := gio.BaseInputStream(stream)
	defer in.Close(context.Background())
	var out []byte
	buf := make([]byte, 64*1024)
	for {
		n, err := in.Read(context.Background(), buf)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return string(out), nil
		}
		out = append(out, buf[:n]...)
	}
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

func (a *app) onSortChanged() {
	cvs, ok := a.view.Sorter().Cast().(*gtk.ColumnViewSorter)
	if !ok {
		return
	}
	state := core.SortState{}
	if col := cvs.PrimarySortColumn(); col != nil {
		state.Field = core.MetadataField(col.Title())
		state.Direction = core.SortAscending
		if cvs.PrimarySortOrder() == gtk.SortDescending {
			state.Direction = core.SortDescending
		}
	}
	a.sort = state
	a.show(a.raw)
}

// show re-sorts with core and replaces the model, keeping the selection.
func (a *app) show(entries []core.Entry) {
	selected := map[string]bool{}
	for _, p := range a.selectedPaths() {
		selected[p] = true
	}
	a.raw = entries
	a.entries = core.SortEntries(entries, a.sort)
	a.byPath = make(map[string]core.Entry, len(a.entries))
	paths := make([]string, len(a.entries))
	for i, e := range a.entries {
		a.byPath[e.Path] = e
		paths[i] = e.Path
	}
	a.model.Splice(0, a.model.NItems(), paths)
	for i, p := range paths {
		if selected[p] {
			a.sel.SelectItem(uint(i), false)
		}
	}
	a.location.SetText(a.locationText())
	a.setStatus(fmt.Sprintf("%d Entries", len(a.entries)))
}

func (a *app) locationText() string {
	folder := a.explorer.CurrentFolder()
	if a.fs.root == "" {
		return folder
	}
	return joinURI(a.fs.root, folder)
}

func (a *app) setStatus(s string) {
	a.status.SetText(s)
	log.Print("status: ", s)
}

// run executes a blocking core call off the main loop and shows the result.
func (a *app) run(what string, action func(context.Context) ([]core.Entry, error)) {
	explorer := a.explorer
	go func() {
		entries, err := action(a.ctx)
		glib.IdleAdd(func() {
			if explorer != a.explorer {
				return
			}
			if err != nil {
				a.setStatus(what + ": " + err.Error())
				return
			}
			a.show(entries)
		})
	}()
}

// openLocation switches the GIO adapter's root when the URI names another
// mount, mounting it through a GtkMountOperation (password dialog) if GVfs
// reports it as not mounted yet.
func (a *app) openLocation(arg string) {
	root, p, err := splitLocation(strings.TrimSpace(arg))
	if err != nil {
		a.setStatus(err.Error())
		return
	}
	if a.fs == nil || a.fs.root != root {
		fs := &gioFS{root: root}
		explorer, err := core.NewExplorer(a.ctx, fs)
		if err != nil {
			a.setStatus(err.Error())
			return
		}
		a.fs, a.explorer = fs, explorer
	}
	explorer := a.explorer
	go func() {
		entries, err := explorer.Open(a.ctx, p)
		glib.IdleAdd(func() {
			if explorer != a.explorer {
				return
			}
			if err != nil && isNotMounted(err) && root != "" {
				a.mount(root, p, arg)
				return
			}
			if err != nil {
				a.setStatus("open: " + err.Error())
				return
			}
			a.show(entries)
			if a.smoke && !a.smokeStarted {
				a.smokeStarted = true
				a.runSmoke()
			}
		})
	}()
}

func (a *app) mount(root, p, arg string) {
	a.setStatus("mounting " + root + " …")
	f := gio.NewFileForURI(joinURI(root, p))
	op := gtk.NewMountOperation(&a.win.Window)
	f.MountEnclosingVolume(a.ctx, gio.MountMountNone, &op.MountOperation, func(res gio.AsyncResulter) {
		if err := f.MountEnclosingVolumeFinish(res); err != nil {
			a.setStatus("mount: " + err.Error())
			return
		}
		a.openLocation(arg)
	})
}

func widgetID(w gtk.Widgetter) uintptr { return coreglib.InternObject(w).Native() }
