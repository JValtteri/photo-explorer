// Package gtkui is the app's GTK4 UI. It drives the unchanged internal/core
// Explorer through a GIO-backed FileSystem adapter. Run starts it on a
// Folder path or a GVfs URI.
//
// Files: shell.go (window, toolbar, breadcrumbs, shortcuts), tree.go (the
// folder tree), detail.go (the ColumnView, icons, activation), grid.go
// (the grid view and the view toggle), thumbs.go (grid thumbnails),
// columns.go (profile columns, header sorting, column chooser, widths),
// preview.go (the preview panel), prefs.go (the preferences window),
// dnd.go (drag and drop), focus.go (Tab between panes, type-ahead),
// winstate.go (window size, tree state, app icon),
// ops.go (context menu, actions, file operations),
// clipboard.go (copy/cut/paste), status.go (status bar), smoke.go (-smoke).
package gtkui

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

type app struct {
	ctx      context.Context // the app's lifetime
	gapp     *gtk.Application
	fs       *gioFS
	explorer *core.Explorer
	// exCtx is the current Explorer's context: listings, metadata reads and
	// Folder Size scans run on it. Core has no Close, so switching location
	// cancels it to stop the old Explorer's background work.
	exCtx    context.Context
	exCancel context.CancelFunc

	win *gtk.ApplicationWindow

	// Toolbar and location bar (shell.go).
	back, forward, up *gtk.Button
	locStack          *gtk.Stack // "crumbs" or "entry"
	crumbScroll       *gtk.ScrolledWindow
	crumbs            *gtk.Box
	locEntry          *gtk.Entry

	// Status bar (status.go).
	message       *gtk.Label // last action or error
	fileStatus    bool       // message is about the selection or the Folder
	metaStatus    string     // core's photo-details summary last shown
	lastSelection []string   // sorted selected Paths, to see real changes
	summary       *gtk.Label // core.StatusSummary
	unsubscribe   func()

	// Detail view (detail.go).
	model   *gtk.StringList
	sel     *gtk.MultiSelection
	view    *gtk.ColumnView
	cols    map[core.MetadataField]*gtk.ColumnViewColumn
	scroll  *gtk.ScrolledWindow
	entries []core.Entry // in display order
	byPath  map[string]core.Entry
	cells   map[uintptr]*cell // by list item
	roots   map[uintptr]*cell // by cell root widget, for drop hit-testing
	icons   map[string]*gio.Icon
	dropRow string // Folder row highlighted during a drag, or ""

	// Grid view (grid.go).
	views                  *gtk.Stack // viewList or viewGrid
	grid                   *gtk.GridView
	gridScroll             *gtk.ScrolledWindow
	tiles                  map[uintptr]*tile // by list item
	tileRoots              map[uintptr]*tile // by tile root widget, for hit-testing
	listToggle, gridToggle *gtk.ToggleButton
	thumbs                 thumbnails // grid thumbnails (thumbs.go)

	// Columns (columns.go).
	config         core.Configuration
	shownFields    []core.MetadataField
	shownProfile   core.FolderProfile
	shownFolder    string
	syncing        bool // the app, not the user, changes columns or sort
	reorderPending bool
	widthTimers    map[core.MetadataField]glib.SourceHandle
	chooser        *chooser
	splices        int // model replacements, for the smoke test

	// File operations (ops.go).
	ops opsUI

	// Preview panel (preview.go).
	pv previewUI

	// Keyboard (focus.go).
	typeahead typeahead

	// Preferences window (prefs.go).
	prefs    prefsUI
	mainMenu *gtk.MenuButton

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
	smokeConfig  string // temporary XDG_CONFIG_HOME of a smoke run
	exitCode     int
}

// Options configure Run.
type Options struct {
	// Start is the Folder path or GVfs URI to open; empty means the saved
	// start Folder, or the home Folder.
	Start string
	// Smoke runs automated checks against the live window, then quits. It
	// uses a throwaway XDG_CONFIG_HOME and XDG_CACHE_HOME.
	Smoke bool
}

// rendererEnv decides the GSK_RENDERER value to set before GTK starts. It
// returns set=false when the user already chose a renderer, which then wins.
// The default is cairo because GTK 4.18's GPU renderer, at a fractional scale
// (for example 115 % on KDE Plasma Wayland), clips the top stroke of letters
// such as T, F, E and B; the cairo renderer draws them crisply.
func rendererEnv(lookup func(string) (string, bool)) (value string, set bool) {
	if _, ok := lookup("GSK_RENDERER"); ok {
		return "", false
	}
	return "cairo", true
}

// Run shows the window and blocks until it closes. It returns the process
// exit code.
func Run(opts Options) int {
	if v, set := rendererEnv(os.LookupEnv); set {
		os.Setenv("GSK_RENDERER", v)
	}
	start := opts.Start
	a := &app{
		ctx: context.Background(), byPath: map[string]core.Entry{},
		cells: map[uintptr]*cell{}, roots: map[uintptr]*cell{}, icons: map[string]*gio.Icon{},
		smoke: opts.Smoke, treeWidth: defaultTreeWidth, treeLoads: make(chan struct{}, 4),
		treeNodes: map[string]*treeNode{}, treeDirty: map[string]bool{},
		treeCells: map[uintptr]*treeCell{}, treeRowRoots: map[uintptr]*treeCell{},
	}
	a.home, _ = os.UserHomeDir()
	glib.SetApplicationName("Photo Explorer")
	a.gapp = gtk.NewApplication("io.github.jvaltteri.PhotoExplorer", gio.ApplicationNonUnique)
	a.gapp.ConnectActivate(func() {
		if a.smoke {
			// Keep the user's preferences out of the smoke run. Set here,
			// after GTK has read its own settings.
			dir, err := os.MkdirTemp("", "photo-explorer-smoke-config-")
			if err != nil {
				log.Fatal(err)
			}
			os.Setenv("XDG_CONFIG_HOME", dir)
			os.Setenv("XDG_CACHE_HOME", dir) // the app icon goes there
			a.smokeConfig = dir
		}
		a.config = config.NewXDG()
		if start == "" {
			if a.smoke {
				// A smoke run never writes to its start Folder; the
				// checkout is a small, static fixture, unlike home.
				start = projectFolder()
			}
			if start == "" {
				start = a.savedStartFolder()
			}
		}
		a.newPreviewPanel()
		a.newThumbnails()
		a.build()
		a.openLocation(start)
	})
	code := a.gapp.Run([]string{os.Args[0]})
	if a.smokeConfig != "" {
		os.RemoveAll(a.smokeConfig)
	}
	if code != 0 {
		return code
	}
	return a.exitCode
}

// savedStartFolder is the start Folder in the preferences, or the home
// Folder.
func (a *app) savedStartFolder() string {
	if prefs, err := a.config.Load(a.ctx); err == nil && prefs.StartFolder != "" {
		return prefs.StartFolder
	}
	return a.home
}

// projectFolder returns the checkout's root, the Folder with go.mod, when the
// binary or the working directory sits inside one, so a smoke run lists a
// small, static fixture instead of the live home Folder. It is "" when there
// is no checkout to find, as with an installed binary run from anywhere.
func projectFolder() string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	for _, dir := range dirs {
		for d := dir; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
				return d
			}
			if parent := filepath.Dir(d); parent == d {
				break
			}
		}
	}
	return ""
}

// run executes a blocking core call off the main loop and shows the result.
func (a *app) run(what string, action func(context.Context) ([]core.Entry, error)) {
	explorer, ctx := a.explorer, a.exCtx
	go func() {
		entries, err := action(ctx)
		glib.IdleAdd(func() {
			if explorer != a.explorer {
				return
			}
			if err != nil {
				a.reportError(what, err)
				return
			}
			a.show(entries)
		})
	}()
}

// reportError shows a failed core call in the status bar. A navigation
// superseded by a newer one comes back as context.Canceled; that is not an
// error the user needs to see.
func (a *app) reportError(what string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	a.setStatus(what + ": " + err.Error())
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
		// Preferences live in the shared XDG preferences.json. Photo
		// metadata is read through the GIO adapter.
		ctx, cancel := context.WithCancel(a.ctx)
		explorer, err := core.NewExplorer(ctx, fs,
			core.WithConfiguration(a.config),
			core.WithMetadataReader(metadata.New(fs)),
			core.WithMetadataWorkers(4),
		)
		if err != nil {
			cancel()
			a.setStatus(err.Error())
			return
		}
		// Stop the old Explorer before the new one starts listing.
		if a.exCancel != nil {
			a.exCancel()
		}
		a.fs, a.explorer, a.exCtx, a.exCancel = fs, explorer, ctx, cancel
		a.shownFolder = ""
		a.watchStatus()
		a.resetTree()
		a.pv.previewer.set(fs)
		a.setThumbFS(fs)
		a.clearPreview()
	}
	explorer, ctx := a.explorer, a.exCtx
	go func() {
		entries, err := explorer.Open(ctx, p)
		glib.IdleAdd(func() {
			if explorer != a.explorer {
				return
			}
			if err != nil && isNotMounted(err) && root != "" {
				a.mount(root, p, arg)
				return
			}
			if err != nil {
				a.reportError("open", err)
				return
			}
			a.show(entries)
			if a.smoke && !a.smokeStarted {
				a.smokeStarted = true
				a.whenMetadataSettled(a.runSmoke)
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
