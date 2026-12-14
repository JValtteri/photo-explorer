package gtkui

import (
	"context"
	"log"
	"path"
	"strings"
	"time"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// appCSS: cell padding keeps rows a comfortable height and gives the text
// room above its ascent (see ticket 21 on clipped text); drop-row
// highlights the Folder row under a drag.
const appCSS = `
columnview > listview > row > cell { padding: 3px 6px; }
.drop-row { background-color: alpha(@theme_selected_bg_color, 0.35); }
.crumb { padding-left: 6px; padding-right: 6px; }
.crumb-current { font-weight: bold; }
`

func (a *app) build() {
	a.win = gtk.NewApplicationWindow(a.gapp)
	a.win.SetTitle("Photo Explorer")
	state := a.restoreWindowState()
	a.installAppIcon()
	a.win.ConnectCloseRequest(func() bool {
		if err := a.saveWindowState(); err != nil {
			log.Print("save window state: ", err)
		}
		return false
	})
	a.buildActions()

	css := gtk.NewCSSProvider()
	css.LoadFromData(appCSS)
	gtk.StyleContextAddProviderForDisplay(a.win.Widget.Display(), css, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)

	box := gtk.NewBox(gtk.OrientationVertical, 0)
	box.Append(a.buildToolbar())
	box.Append(gtk.NewSeparator(gtk.OrientationHorizontal))
	a.paned = gtk.NewPaned(gtk.OrientationHorizontal)
	a.paned.SetStartChild(a.buildTree())
	a.paned.SetEndChild(a.buildPreview(a.buildViews(a.buildDetail())))
	a.paned.SetResizeStartChild(false)
	a.paned.SetShrinkStartChild(false)
	a.paned.SetPosition(a.treeWidth)
	a.paned.SetVExpand(true)
	box.Append(a.paned)
	box.Append(gtk.NewSeparator(gtk.OrientationHorizontal))
	box.Append(a.buildStatusBar())
	a.win.SetChild(box)
	a.win.AddController(a.shortcuts())
	a.win.AddController(a.paneKeys())
	if state.TreeHidden {
		a.setTreeVisible(false)
	}
	a.win.Present()
}

func iconButton(icon, tooltip string, onClick func()) *gtk.Button {
	b := gtk.NewButtonFromIconName(icon)
	b.SetTooltipText(tooltip)
	b.AddCSSClass("flat")
	b.ConnectClicked(onClick)
	return b
}

// actionButton is a toolbar button for a window action (ops.go); it greys
// out with the action.
func actionButton(icon, tooltip, action string) *gtk.Button {
	b := gtk.NewButtonFromIconName(icon)
	b.SetTooltipText(tooltip)
	b.AddCSSClass("flat")
	b.SetActionName("win." + action)
	return b
}

func (a *app) buildToolbar() gtk.Widgetter {
	a.back = iconButton("go-previous-symbolic", "Back (Alt+Left)", a.goBack)
	a.forward = iconButton("go-next-symbolic", "Forward (Alt+Right)", a.goForward)
	a.up = iconButton("go-up-symbolic", "Up (Alt+Up, Backspace)", a.goUp)
	for _, b := range []*gtk.Button{a.back, a.forward, a.up} {
		b.SetSensitive(false)
	}

	a.treeToggle = gtk.NewToggleButton()
	a.treeToggle.SetIconName("sidebar-show-symbolic")
	a.treeToggle.SetTooltipText("Folder tree (F9)")
	a.treeToggle.AddCSSClass("flat")
	a.treeToggle.SetActive(true)
	a.treeToggle.ConnectToggled(func() { a.setTreeVisible(a.treeToggle.Active()) })

	bar := gtk.NewBox(gtk.OrientationHorizontal, 2)
	bar.SetMarginTop(4)
	bar.SetMarginBottom(4)
	bar.SetMarginStart(4)
	bar.SetMarginEnd(4)
	bar.Append(a.treeToggle)
	bar.Append(a.back)
	bar.Append(a.forward)
	bar.Append(a.up)
	bar.Append(a.buildLocationBar())
	bar.Append(iconButton("view-refresh-symbolic", "Refresh (F5)", func() { a.run("refresh", a.explorer.Refresh) }))
	bar.Append(gtk.NewSeparator(gtk.OrientationVertical))
	bar.Append(actionButton("folder-new-symbolic", "New Folder (Ctrl+Shift+N)", "new-folder"))
	bar.Append(actionButton("edit-copy-symbolic", "Copy (Ctrl+C)", "copy"))
	bar.Append(actionButton("edit-cut-symbolic", "Cut (Ctrl+X)", "cut"))
	bar.Append(actionButton("edit-paste-symbolic", "Paste (Ctrl+V)", "paste"))
	bar.Append(actionButton("user-trash-symbolic", "Move to Trash (Delete)", "trash"))
	bar.Append(gtk.NewSeparator(gtk.OrientationVertical))
	bar.Append(a.buildViewToggle())
	bar.Append(a.buildPreviewToggle())
	bar.Append(a.buildMainMenu())
	return bar
}

// buildMainMenu is the menu button at the right end of the toolbar.
func (a *app) buildMainMenu() gtk.Widgetter {
	prefs := gio.NewSimpleAction("preferences", nil)
	prefs.ConnectActivate(func(*glib.Variant) { a.openPreferences() })
	a.win.AddAction(prefs)
	menu := gio.NewMenu()
	menu.AppendItem(menuItem("Preferences", "preferences", "<Control>comma"))
	b := gtk.NewMenuButton()
	b.SetIconName("open-menu-symbolic")
	b.SetTooltipText("Main menu")
	b.AddCSSClass("flat")
	b.SetMenuModel(menu)
	a.mainMenu = b
	return b
}

func (a *app) goBack()    { a.run("back", a.explorer.Back) }
func (a *app) goForward() { a.run("forward", a.explorer.Forward) }
func (a *app) goUp()      { a.run("up", a.explorer.Up) }

// buildLocationBar is a stack of the breadcrumb buttons and an editable
// location field. Only one is mapped at a time, so the field's text drop
// target is not in the way during file drags.
func (a *app) buildLocationBar() gtk.Widgetter {
	a.crumbs = gtk.NewBox(gtk.OrientationHorizontal, 0)
	a.crumbs.SetHExpand(true)
	a.crumbScroll = gtk.NewScrolledWindow()
	a.crumbScroll.SetPolicy(gtk.PolicyExternal, gtk.PolicyNever)
	a.crumbScroll.SetChild(a.crumbs)
	a.crumbScroll.SetHExpand(true)
	// A click on empty breadcrumb space edits the location. Crumb buttons
	// claim their own clicks, and the pick check skips them anyway.
	click := gtk.NewGestureClick()
	click.ConnectReleased(func(_ int, x, y float64) {
		picked := a.crumbScroll.Pick(x, y, gtk.PickDefault)
		for picked != nil {
			w := gtk.BaseWidget(picked)
			if _, isButton := picked.(*gtk.Button); isButton {
				return
			}
			if widgetID(w) == widgetID(a.crumbScroll) {
				break
			}
			picked = w.Parent()
		}
		a.editLocation()
	})
	a.crumbScroll.AddController(click)

	a.locEntry = gtk.NewEntry()
	a.locEntry.SetHExpand(true)
	a.locEntry.SetPlaceholderText("Path or URI (sftp://, smb://, davs://…)")
	a.locEntry.ConnectActivate(func() {
		text := a.locEntry.Text()
		a.showCrumbs()
		a.openLocation(text)
	})
	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool {
		return a.locationKey(keyval, state)
	})
	a.locEntry.AddController(keys)
	focus := gtk.NewEventControllerFocus()
	focus.ConnectLeave(func() { glib.IdleAdd(a.showCrumbs) })
	a.locEntry.AddController(focus)

	a.locStack = gtk.NewStack()
	a.locStack.SetHExpand(true)
	a.locStack.AddNamed(a.crumbScroll, "crumbs")
	a.locStack.AddNamed(a.locEntry, "entry")
	a.locStack.SetVisibleChildName("crumbs")
	return a.locStack
}

// locationKey handles Escape and Tab in the location field. Tab completes
// the path (ticket 42) instead of moving the focus on; Shift+Tab still
// leaves the field.
func (a *app) locationKey(keyval uint, state gdk.ModifierType) bool {
	switch {
	case keyval == gdk.KEY_Escape:
		a.showCrumbs()
		return true
	case keyval == gdk.KEY_Tab && state&(gdk.ShiftMask|gdk.ControlMask|gdk.AltMask) == 0:
		a.completeLocationEntry(nil)
		return true
	}
	return false
}

// completeLocationEntry Tab-completes the location field from the Folders
// listed through a gioFS for the typed Folder, so GIO URIs on a mounted
// location complete the same way as local paths. The listing runs off the
// main loop; the result is dropped if the text changed meanwhile. A Tab
// that cannot complete further lists the candidates in the status bar.
// done, if set, runs after the field is updated.
func (a *app) completeLocationEntry(done func()) {
	text := a.locEntry.Text()
	finish := func() {
		if done != nil {
			done()
		}
	}
	apply := func(folders []string) {
		completed, matches := completeLocation(text, folders)
		if a.locEntry.Text() != text || a.locStack.VisibleChildName() != "entry" {
			finish()
			return
		}
		if completed != text {
			a.locEntry.SetText(completed)
			a.locEntry.SetPosition(-1)
		} else if len(matches) > 1 {
			a.setFileStatus(strings.Join(matches, " "))
		}
		finish()
	}
	dir, _, ok := splitCompletion(text)
	if !ok {
		apply(nil)
		return
	}
	root, p, err := splitLocation(dir)
	if err != nil {
		apply(nil)
		return
	}
	fs := &gioFS{root: root}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
		defer cancel()
		infos, _ := fs.List(ctx, p)
		var folders []string
		for _, info := range infos {
			if info.IsFolder {
				// Path, not the display Name, so the text stays a real path.
				folders = append(folders, path.Base(info.Path))
			}
		}
		glib.IdleAdd(func() { apply(folders) })
	}()
}

// editLocation swaps the breadcrumbs for the editable location field.
func (a *app) editLocation() {
	if a.explorer != nil {
		a.locEntry.SetText(a.locationText())
	}
	a.locStack.SetVisibleChildName("entry")
	a.locEntry.GrabFocus()
}

// showCrumbs returns from the location field to the breadcrumbs.
func (a *app) showCrumbs() {
	if a.locStack.VisibleChildName() == "crumbs" {
		return
	}
	a.locStack.SetVisibleChildName("crumbs")
	a.focusList()
}

func (a *app) locationText() string {
	folder := a.explorer.CurrentFolder()
	if a.fs.root == "" {
		return folder
	}
	return joinURI(a.fs.root, folder)
}

// refreshNavigation syncs the toolbar and breadcrumbs with core.
func (a *app) refreshNavigation() {
	a.back.SetSensitive(a.explorer.CanBack())
	a.forward.SetSensitive(a.explorer.CanForward())
	a.up.SetSensitive(a.explorer.CanUp())
	a.win.SetTitle(a.locationText() + " — Photo Explorer")

	for child := a.crumbs.FirstChild(); child != nil; child = a.crumbs.FirstChild() {
		a.crumbs.Remove(child)
	}
	crumbs := crumbLabels(a.fs.root, a.explorer.Breadcrumbs())
	for i, c := range crumbs {
		if i > 0 && crumbs[i-1].Path != "/" {
			sep := gtk.NewLabel("/")
			sep.AddCSSClass("dim-label")
			a.crumbs.Append(sep)
		}
		b := gtk.NewButtonWithLabel(c.Name)
		b.AddCSSClass("flat")
		b.AddCSSClass("crumb")
		if i == len(crumbs)-1 {
			b.AddCSSClass("crumb-current")
		}
		target := c.Path
		b.ConnectClicked(func() { a.navigateTo(target) })
		a.crumbs.Append(b)
	}
	// Keep the current Folder in view when the path is wider than the bar.
	glib.IdleAdd(func() {
		adj := a.crumbScroll.HAdjustment()
		adj.SetValue(adj.Upper())
	})
}

// shortcuts are window-wide. They run in the bubble phase, so a focused
// text field (location, name popover) keeps Backspace, Delete, Ctrl+A and
// Ctrl+C/X/V for its text. Enter is the list's own activation (detail.go).
func (a *app) shortcuts() *gtk.EventControllerKey {
	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool { return a.onKey(keyval, state) })
	return keys
}

// escapeSelection clears the list selection when the focus is in the
// list or the tree, so the status bar and preview show the Folder again.
// Elsewhere Escape is left alone; the location field handles its own.
func (a *app) escapeSelection() bool {
	if pane := a.currentPane(); pane != 0 && pane != 1 {
		return false
	}
	a.sel.UnselectAll()
	a.clearFileStatus()
	return true
}

// onKey handles one window-wide key press and reports whether it did.
// File operations go through the window actions, so a disabled action
// (Rename with two Entries selected) ignores its key.
func (a *app) onKey(keyval uint, state gdk.ModifierType) bool {
	ctrl := state&gdk.ControlMask != 0
	shift := state&gdk.ShiftMask != 0
	alt := state&gdk.AltMask != 0
	switch {
	case alt && keyval == gdk.KEY_Left:
		a.goBack()
	case alt && keyval == gdk.KEY_Right:
		a.goForward()
	case alt && keyval == gdk.KEY_Up:
		a.goUp()
	case keyval == gdk.KEY_BackSpace:
		a.goUp()
	case ctrl && shift && (keyval == gdk.KEY_N || keyval == gdk.KEY_n):
		a.activateAction("new-folder")
	case ctrl && shift && (keyval == gdk.KEY_F || keyval == gdk.KEY_f):
		a.activateAction("new-file")
	case ctrl && keyval == gdk.KEY_comma:
		a.openPreferences()
	case ctrl && !shift && !alt && (keyval == gdk.KEY_1 || keyval == gdk.KEY_KP_1):
		a.setGridView(false)
	case ctrl && !shift && !alt && (keyval == gdk.KEY_2 || keyval == gdk.KEY_KP_2):
		a.setGridView(true)
	case ctrl && keyval == gdk.KEY_l:
		a.editLocation()
	case ctrl && keyval == gdk.KEY_a:
		a.activateAction("select-all")
	case ctrl && keyval == gdk.KEY_c:
		a.activateAction("copy")
	case ctrl && keyval == gdk.KEY_x:
		a.activateAction("cut")
	case ctrl && keyval == gdk.KEY_v:
		a.activateAction("paste")
	case keyval == gdk.KEY_F2:
		a.activateAction("rename")
	case keyval == gdk.KEY_Delete:
		a.activateAction("trash")
	case keyval == gdk.KEY_F9:
		a.setTreeVisible(!a.treeScroll.Visible())
	case keyval == gdk.KEY_F11:
		a.setPreviewOpen(!a.pv.box.Visible())
	case keyval == gdk.KEY_F5:
		a.run("refresh", a.explorer.Refresh)
	case keyval == gdk.KEY_Escape && !ctrl && !shift && !alt:
		return a.escapeSelection()
	default:
		return false
	}
	return true
}
