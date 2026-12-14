package gtkui

import (
	"log"
	"path"
	"slices"
	"strings"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// defaultTreeWidth is the folder tree's starting width in pixels.
const defaultTreeWidth = 220

// treeNode caches one Folder's child Folders for the tree. model is handed
// to GtkTreeListModel as the Folder's children and is updated in place, so
// expanded rows below survive a reload.
type treeNode struct {
	model    *gtk.StringList
	children []string // child Folder paths, in core.ChildFolders order
	loading  bool
	loaded   bool // at least one listing finished (failed listings count as empty)
	shown    bool // GTK has asked whether this Folder has children
}

// expandable is what the tree shows: an expander until a listing says the
// Folder has no child Folders.
func (n *treeNode) expandable() bool { return !n.loaded || len(n.children) > 0 }

// treeCell is one bound tree row.
type treeCell struct {
	root  *gtk.TreeExpander
	icon  *gtk.Image
	label *gtk.Label
	path  string
}

func (a *app) buildTree() gtk.Widgetter {
	a.treeSel = gtk.NewSingleSelection(nil)
	a.treeSel.SetAutoselect(false)
	a.treeSel.SetCanUnselect(true)
	a.treeSel.ConnectSelectionChanged(func(_, _ uint) { a.onTreeSelected() })
	a.treeView = gtk.NewListView(a.treeSel, &a.treeFactory().ListItemFactory)
	a.treeView.AddCSSClass("navigation-sidebar")

	a.treeScroll = gtk.NewScrolledWindow()
	a.treeScroll.SetPolicy(gtk.PolicyAutomatic, gtk.PolicyAutomatic)
	a.treeScroll.SetChild(a.treeView)
	// One drop target for the whole tree, as for the detail list (dnd.go).
	a.treeScroll.AddController(a.dropTarget(dropZone{rowAt: a.treeFolderAt, highlight: a.setTreeDropRow}))
	return a.treeScroll
}

// resetTree rebuilds the roots for the current adapter: Home and / locally,
// the mount root for a GVfs location. Cached listings are dropped, and
// loads still running for the previous Explorer are ignored.
func (a *app) resetTree() {
	a.treeGen++
	a.treeNodes = map[string]*treeNode{}
	a.treeDirty = map[string]bool{}
	a.treeReveal = ""
	a.treeRootPaths = treeRoots(a.fs.root, a.home)
	a.treeRoots = gtk.NewStringList(a.treeRootPaths)
	a.treeModel = gtk.NewTreeListModel(a.treeRoots, false, false, a.treeChildModel)
	a.treeSyncing = true
	a.treeSel.SetModel(a.treeModel)
	a.treeSyncing = false
}

// treeChildModel is GtkTreeListModel's create function. GTK also calls it
// just to decide whether a row gets an expander, so it must not block: it
// returns the cached model and starts a listing if there is none yet.
func (a *app) treeChildModel(item *coreglib.Object) *gio.ListModel {
	n := a.treeNode(item.Cast().(*gtk.StringObject).String())
	n.shown = true
	if !n.expandable() {
		return nil
	}
	return &n.model.ListModel
}

// treeNode returns the cache entry for a Folder, starting its listing when
// it is new.
func (a *app) treeNode(p string) *treeNode {
	n, ok := a.treeNodes[p]
	if !ok {
		n = &treeNode{model: gtk.NewStringList(nil)}
		a.treeNodes[p] = n
		a.loadTreeNode(p)
	}
	return n
}

// loadTreeNode lists a Folder's child Folders off the main loop. At most
// four listings run at once, so a tall tree on a slow mount does not open
// dozens of connections.
func (a *app) loadTreeNode(p string) {
	n := a.treeNodes[p]
	if n == nil || n.loading {
		return
	}
	n.loading = true
	explorer, ctx, gen := a.explorer, a.exCtx, a.treeGen
	go func() {
		a.treeLoads <- struct{}{}
		folders, err := explorer.ChildFolders(ctx, p)
		<-a.treeLoads
		paths := make([]string, len(folders))
		for i, f := range folders {
			paths[i] = f.Path
		}
		glib.IdleAdd(func() {
			if gen != a.treeGen {
				return
			}
			if err != nil {
				// A Folder the user may not read (many under /) just
				// loses its expander; other failures are worth a log line.
				if !isPermissionDenied(err) {
					log.Printf("tree: list %s: %v", p, err)
				}
				paths = nil
			}
			a.applyTreeNode(p, paths)
		})
	}()
}

// applyTreeNode updates a node's model in place. When the Folder gains its
// first or loses its last child Folder, its row is re-inserted in its
// parents so GTK asks the create function again and shows or hides the
// expander.
func (a *app) applyTreeNode(p string, paths []string) {
	n := a.treeNodes[p]
	if n == nil {
		return
	}
	before := n.expandable()
	a.treeSyncing = true
	for _, op := range spliceOps(n.children, paths) {
		n.model.Splice(op.pos, op.remove, op.add)
	}
	n.children, n.loading, n.loaded = paths, false, true
	if n.shown && before != n.expandable() {
		hadSelection := a.treeSel.SelectedItem() != nil
		a.reinsertTreeRow(p)
		if hadSelection && a.treeSel.SelectedItem() == nil {
			// The re-inserted row was the selected one: select it again.
			a.treeReveal = a.explorer.CurrentFolder()
		}
	}
	a.treeSyncing = false
	a.continueReveal()
}

func (a *app) reinsertTreeRow(p string) {
	if i := slices.Index(a.treeRootPaths, p); i >= 0 {
		a.treeRoots.Splice(uint(i), 1, []string{p})
	}
	if parent, ok := a.treeNodes[path.Dir(p)]; ok && path.Dir(p) != p {
		if i := slices.Index(parent.children, p); i >= 0 {
			parent.model.Splice(uint(i), 1, []string{p})
		}
	}
}

// syncTree runs after every listing shown in the detail view: it reloads
// the current Folder's children (and Folders a drop changed) if the tree
// has them cached, then expands and selects the current Folder.
func (a *app) syncTree() {
	if a.treeModel == nil {
		return
	}
	current := a.explorer.CurrentFolder()
	a.treeDirty[current] = true
	for p := range a.treeDirty {
		if _, ok := a.treeNodes[p]; ok {
			a.loadTreeNode(p)
		}
	}
	clear(a.treeDirty)
	a.treeReveal = current
	a.continueReveal()
}

// continueReveal expands the tree from a root down to the Folder being
// revealed. It stops at a Folder still listing and is called again when
// that listing lands.
func (a *app) continueReveal() {
	target := a.treeReveal
	if target == "" {
		return
	}
	root, chain := revealChain(a.treeRootPaths, target)
	if root < 0 {
		a.finishReveal(nil)
		return
	}
	row := a.treeModel.ChildRow(uint(root))
	for i, next := range chain[1:] {
		n := a.treeNode(chain[i])
		if !n.loaded {
			return
		}
		idx := slices.Index(n.children, next)
		if idx < 0 || row == nil {
			break
		}
		row.SetExpanded(true)
		child := row.ChildRow(uint(idx))
		if child == nil {
			break
		}
		row = child
	}
	a.finishReveal(row)
}

func (a *app) finishReveal(row *gtk.TreeListRow) {
	a.treeReveal = ""
	a.treeSyncing = true
	if row == nil {
		a.treeSel.UnselectAll()
	} else {
		pos := row.Position()
		a.treeSel.SetSelected(pos)
		a.treeView.ScrollTo(pos, gtk.ListScrollNone, nil)
	}
	a.treeSyncing = false
	if hook := a.afterReveal; hook != nil {
		a.afterReveal = nil
		hook()
	}
}

// onTreeSelected navigates when the user picks another Folder.
func (a *app) onTreeSelected() {
	if a.treeSyncing {
		return
	}
	item := a.treeSel.SelectedItem()
	if item == nil {
		return
	}
	if p := rowPath(item.Cast().(*gtk.TreeListRow)); p != a.explorer.CurrentFolder() {
		a.navigateTo(p)
	}
}

func rowPath(row *gtk.TreeListRow) string {
	return row.Item().Cast().(*gtk.StringObject).String()
}

func (a *app) treeFactory() *gtk.SignalListItemFactory {
	f := gtk.NewSignalListItemFactory()
	f.ConnectSetup(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := &treeCell{root: gtk.NewTreeExpander(), icon: gtk.NewImage(), label: gtk.NewLabel("")}
		c.label.SetXAlign(0)
		c.label.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		box := gtk.NewBox(gtk.OrientationHorizontal, 6)
		box.Append(c.icon)
		box.Append(c.label)
		c.root.SetChild(box)
		a.treeCells[obj.Native()] = c
		a.treeRowRoots[widgetID(c.root)] = c
		li.SetChild(c.root)
	})
	f.ConnectBind(func(obj *coreglib.Object) {
		li := obj.Cast().(listCell)
		c := a.treeCells[obj.Native()]
		row := li.Item().Cast().(*gtk.TreeListRow)
		c.root.SetListRow(row)
		c.path = rowPath(row)
		name, icon := path.Base(c.path), "folder"
		if row.Depth() == 0 {
			name, icon = treeRootLabel(a.fs.root, a.home, c.path)
		}
		c.label.SetText(name)
		c.icon.SetFromIconName(icon)
		if c.path == a.treeDrop {
			c.root.AddCSSClass("drop-row")
		} else {
			c.root.RemoveCSSClass("drop-row")
		}
	})
	f.ConnectUnbind(func(obj *coreglib.Object) {
		if c, ok := a.treeCells[obj.Native()]; ok {
			c.root.SetListRow(nil)
			c.path = ""
		}
	})
	f.ConnectTeardown(func(obj *coreglib.Object) {
		if c, ok := a.treeCells[obj.Native()]; ok {
			delete(a.treeRowRoots, widgetID(c.root))
			delete(a.treeCells, obj.Native())
		}
	})
	return f
}

// treeFolderAt returns the Folder of the tree row under (x, y) in the tree's
// scrolled window, or "".
func (a *app) treeFolderAt(x, y float64) string {
	picked := a.treeScroll.Pick(x, y, gtk.PickDefault)
	for picked != nil {
		w := gtk.BaseWidget(picked)
		if w == nil || widgetID(w) == widgetID(a.treeScroll) {
			return ""
		}
		if c, ok := a.treeRowRoots[widgetID(w)]; ok {
			return c.path
		}
		picked = w.Parent()
	}
	return ""
}

// setTreeDropRow highlights the tree rows of the Folder under a drag.
func (a *app) setTreeDropRow(p string) {
	if p == a.treeDrop {
		return
	}
	for _, c := range a.treeCells {
		switch c.path {
		case a.treeDrop:
			c.root.RemoveCSSClass("drop-row")
		case p:
			c.root.AddCSSClass("drop-row")
		}
	}
	a.treeDrop = p
}

// setTreeVisible collapses or restores the tree, keeping its width.
func (a *app) setTreeVisible(visible bool) {
	if visible == a.treeScroll.Visible() {
		return
	}
	if !visible {
		a.treeWidth = a.paned.Position()
		a.treeScroll.SetVisible(false)
	} else {
		a.treeScroll.SetVisible(true)
		a.paned.SetPosition(a.treeWidth)
	}
	if a.treeToggle.Active() != visible {
		a.treeToggle.SetActive(visible)
	}
}

// treeRoots: Home and / for the local filesystem, only the mount root for a
// GVfs location (core sees mount-relative paths there).
func treeRoots(fsRoot, home string) []string {
	if fsRoot != "" || home == "" || home == "/" {
		return []string{"/"}
	}
	return []string{home, "/"}
}

// treeRootLabel names a root row and picks its icon.
func treeRootLabel(fsRoot, home, p string) (name, icon string) {
	switch {
	case fsRoot != "":
		return fsRoot, "folder-remote"
	case p == "/":
		return "/", "drive-harddisk"
	case p == home:
		return "Home", "user-home"
	}
	return path.Base(p), "folder"
}

// revealChain picks the root that most closely contains target and returns
// the Folders from that root down to target. root is -1 when no root
// contains target.
func revealChain(roots []string, target string) (root int, chain []string) {
	root = -1
	for i, r := range roots {
		if folderContains(r, target) && (root < 0 || len(r) > len(roots[root])) {
			root = i
		}
	}
	if root < 0 {
		return -1, nil
	}
	for p := target; ; p = path.Dir(p) {
		chain = append(chain, p)
		if p == roots[root] || p == "/" {
			break
		}
	}
	slices.Reverse(chain)
	return root, chain
}

func folderContains(folder, p string) bool {
	return folder == p || folder == "/" && strings.HasPrefix(p, "/") || strings.HasPrefix(p, folder+"/")
}

// spliceOp replaces remove items at pos with add.
type spliceOp struct {
	pos    uint
	remove uint
	add    []string
}

// spliceOps turns old into new with small edits, so rows (and their
// expanded state) that are in both lists stay in place.
func spliceOps(old, new []string) []spliceOp {
	keep := make(map[string]bool, len(new))
	for _, p := range new {
		keep[p] = true
	}
	work := slices.Clone(old)
	var ops []spliceOp
	i := 0
	for _, want := range new {
		for i < len(work) && !keep[work[i]] {
			ops = append(ops, spliceOp{pos: uint(i), remove: 1})
			work = slices.Delete(work, i, i+1)
		}
		if i < len(work) && work[i] == want {
			i++
			continue
		}
		if j := slices.Index(work[i:], want); j >= 0 {
			ops = append(ops, spliceOp{pos: uint(i + j), remove: 1})
			work = slices.Delete(work, i+j, i+j+1)
		}
		ops = append(ops, spliceOp{pos: uint(i), add: []string{want}})
		work = slices.Insert(work, i, want)
		i++
	}
	if i < len(work) {
		ops = append(ops, spliceOp{pos: uint(i), remove: uint(len(work) - i)})
	}
	return ops
}
