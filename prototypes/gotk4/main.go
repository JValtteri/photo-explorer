// Command gotk4 is the GTK4 prototype UI. It drives the unchanged
// internal/core Explorer through a GIO-backed FileSystem adapter. Run it with
// a Folder path or a GVfs URI as the argument.
//
// Files: shell.go (window, toolbar, breadcrumbs, shortcuts), tree.go (the
// folder tree), detail.go (the ColumnView, icons, activation, trash),
// dnd.go (drag and drop),
// clipboard.go (copy/cut/paste), status.go (status bar), smoke.go (-smoke).
package main

import (
	"context"
	"flag"
	"os"
	"strings"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type app struct {
	ctx      context.Context
	gapp     *gtk.Application
	fs       *gioFS
	explorer *core.Explorer

	win *gtk.ApplicationWindow

	// Toolbar and location bar (shell.go).
	back, forward, up *gtk.Button
	locStack          *gtk.Stack // "crumbs" or "entry"
	crumbScroll       *gtk.ScrolledWindow
	crumbs            *gtk.Box
	locEntry          *gtk.Entry

	// Status bar (status.go).
	message     *gtk.Label // last action or error
	summary     *gtk.Label // core.StatusSummary
	unsubscribe func()

	// Detail view (detail.go).
	model   *gtk.StringList
	sel     *gtk.MultiSelection
	view    *gtk.ColumnView
	cols    map[core.MetadataField]*gtk.ColumnViewColumn
	scroll  *gtk.ScrolledWindow
	raw     []core.Entry // as listed by core
	entries []core.Entry // in display order
	byPath  map[string]core.Entry
	sort    core.SortState
	cells   map[uintptr]*cell // by list item
	roots   map[uintptr]*cell // by cell root widget, for drop hit-testing
	icons   map[string]*gio.Icon
	dropRow string // Folder row highlighted during a drag, or ""

	// Folder tree (tree.go).
	paned         *gtk.Paned
	treeToggle    *gtk.ToggleButton
	treeWidth     int
	treeScroll    *gtk.ScrolledWindow
	treeView      *gtk.ListView
	treeSel       *gtk.SingleSelection
	treeModel     *gtk.TreeListModel
	treeRoots     *gtk.StringList
	treeRootPaths []string
	home          string
	treeNodes     map[string]*treeNode
	treeDirty     map[string]bool // Folders whose children a drop changed
	treeLoads     chan struct{}   // limits concurrent ChildFolders calls
	treeGen       int             // bumped when the adapter changes
	treeReveal    string          // Folder still being expanded to, or ""
	treeSyncing   bool            // selection changes come from the app
	treeDrop      string          // tree Folder highlighted during a drag
	treeCells     map[uintptr]*treeCell
	treeRowRoots  map[uintptr]*treeCell // by expander widget
	afterReveal   func()                // smoke hook

	smoke        bool
	smokeStarted bool
	afterShow    func() // smoke hook, called once after the next show
	exitCode     int
}

func main() {
	smoke := flag.Bool("smoke", false, "run automated checks against the live window, then quit")
	flag.Parse()
	start := flag.Arg(0)
	if start == "" {
		start, _ = os.UserHomeDir()
	}

	a := &app{
		ctx: context.Background(), byPath: map[string]core.Entry{},
		cells: map[uintptr]*cell{}, roots: map[uintptr]*cell{}, icons: map[string]*gio.Icon{},
		smoke: *smoke, treeWidth: defaultTreeWidth, treeLoads: make(chan struct{}, 4),
		treeNodes: map[string]*treeNode{}, treeDirty: map[string]bool{},
		treeCells: map[uintptr]*treeCell{}, treeRowRoots: map[uintptr]*treeCell{},
	}
	a.home, _ = os.UserHomeDir()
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

func (a *app) navigateTo(folder string) {
	a.run("open", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Navigate(ctx, folder) })
}

// openLocation switches the GIO adapter's root when the URI names another
// mount, mounting it through a GtkMountOperation (password dialog) if GVfs
// reports it as not mounted yet. A location on the current mount is a normal
// Navigate, so it joins the Back history.
func (a *app) openLocation(arg string) {
	root, p, err := splitLocation(strings.TrimSpace(arg))
	if err != nil {
		a.setStatus(err.Error())
		return
	}
	if a.fs != nil && a.fs.root == root && a.explorer.CurrentFolder() != "" {
		a.navigateTo(p)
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
		a.watchStatus()
		a.resetTree()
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
