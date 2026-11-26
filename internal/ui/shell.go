// Package ui builds the Fyne shell. It reads Entries only through core and
// never touches the operating-system filesystem.
package ui

import (
	"context"
	"errors"
	"log"
	"path"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Shell is the single-window detail view for one Folder. Navigation chrome
// turns user gestures into core commands; all browsing still happens through
// the core FileSystem port.
type Shell struct {
	ctx      context.Context
	explorer *core.Explorer
	entries  []core.Entry
	table    *widget.Table
	status   *widget.Label

	navBar        *fyne.Container
	statusBar     *widget.Label
	backButton    *widget.Button
	forwardButton *widget.Button
	upButton      *widget.Button
	treeButton    *widget.Button
	selectButton  *widget.Button
	split         *container.Split
	tree          *widget.Tree

	treeChildren map[string][]widget.TreeNodeID
	treeNames    map[string]string
	treeShown    bool
	navSeq       atomic.Uint64

	panel      *core.PreviewPanel
	window     fyne.Window
	previewSeq atomic.Uint64

	previewSplit         *container.Split
	previewContent       *fyne.Container
	previewToggleButton  *widget.Button
	previewDevelopButton *widget.Button
	previewFieldsButton  *widget.Button
	previewImage         *canvas.Image
	previewPlaceholder   *widget.Label
	previewPile          *fyne.Container
	previewFields        *widget.Label
	previewStatus        *widget.Label
	previewConfig        *fyne.Container
	previewPhotoProfile  bool
}

// NewShell opens a start Folder through core and builds its detail view with
// breadcrumb, history and folder-tree navigation. Callers that want the preview
// panel use NewShellWithPreview.
func NewShell(ctx context.Context, explorer *core.Explorer, folder string) (*Shell, error) {
	return NewShellWithPreview(ctx, explorer, nil, folder)
}

// NewShellWithPreview builds the detail view and a collapsible preview panel.
// The panel is the only consumer of the core.PreviewPanel in the UI.
func NewShellWithPreview(ctx context.Context, explorer *core.Explorer, preview *core.PreviewPanel, folder string) (*Shell, error) {
	entries, err := explorer.Open(ctx, folder)
	if err != nil {
		return nil, err
	}
	if preview == nil {
		preview = core.NewPreviewPanel(nil, nil)
	}
	if err := preview.Load(ctx); err != nil {
		log.Printf("load preview panel: %v", err)
	}
	shell := &Shell{
		ctx:          ctx,
		explorer:     explorer,
		entries:      entries,
		treeChildren: make(map[string][]widget.TreeNodeID),
		treeNames:    make(map[string]string),
		treeShown:    true,
		panel:        preview,
	}
	shell.statusBar = widget.NewLabel("")
	explorer.OnStatusChanged(func(status core.StatusBar) {
		if status.Folder != explorer.CurrentFolder() {
			return
		}
		fyne.Do(func() { shell.statusBar.SetText(status.Text) })
	})
	shell.newTable()
	shell.newNavigation()
	shell.tree = shell.newTree()
	shell.split = container.NewHSplit(shell.tree, shell.table)
	shell.split.Offset = 0.22
	shell.newPreview()
	shell.previewSplit = container.NewHSplit(shell.split, shell.previewContent)
	shell.applyPreviewLayout()
	shell.refreshNavigation()

	// Metadata failures stay non-modal: a status label beside the detail view
	// reports them while blank fields keep the list readable.
	shell.status = widget.NewLabel(explorer.Status())
	shell.status.Wrapping = fyne.TextWrapWord
	shell.refreshStatus()
	return shell, nil
}

// CanvasObject is the content to place in a Fyne window.
func (s *Shell) CanvasObject() fyne.CanvasObject {
	bottom := container.NewVBox(s.status, s.statusBar)
	return container.NewBorder(s.navBar, bottom, nil, nil, s.previewSplit)
}

// Entries returns the Entries currently shown in the detail view.
func (s *Shell) Entries() []core.Entry {
	return append([]core.Entry(nil), s.entries...)
}

func (s *Shell) newTable() {
	s.table = widget.NewTable(
		func() (int, int) { return len(s.entries), len(core.AllMetadataFields) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, object fyne.CanvasObject) {
			s.updateCell(id, object.(*widget.Label))
		},
	)
	s.table.ShowHeaderRow = true
	s.table.CreateHeader = func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.TextStyle.Bold = true
		return label
	}
	s.table.UpdateHeader = func(id widget.TableCellID, object fyne.CanvasObject) {
		label := object.(*widget.Label)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(core.AllMetadataFields) {
			label.SetText(string(core.AllMetadataFields[id.Col]))
			return
		}
		label.SetText("")
	}
	s.table.SetRowHeight(-1, 32)
	for column := range core.AllMetadataFields {
		width := float32(150)
		if column == 0 {
			width = 240
		}
		s.table.SetColumnWidth(column, width)
	}
	s.table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 || id.Row >= len(s.entries) {
			return
		}
		paths := []string{s.entries[id.Row].Path}
		// Ctrl-click adds to the selection; a plain click starts a new one.
		// Fyne's Table highlights one cell, but the selection itself lives in
		// core and may hold several Entries.
		if selectionModifier()&fyne.KeyModifierControl != 0 {
			for _, entry := range s.explorer.Selection() {
				if entry.Path != paths[0] {
					paths = append(paths, entry.Path)
				}
			}
		}
		s.explorer.SetSelection(paths)
		s.focusSelection(s.explorer.Selection(), s.photoFolderFor(s.entries[id.Row]))
		s.refreshNavigation()
	}
	s.table.OnUnselected = func(widget.TableCellID) {
		if selectionModifier()&fyne.KeyModifierControl != 0 {
			return
		}
		s.explorer.SetSelection(nil)
		s.previewSeq.Add(1)
		s.clearPreview()
		s.refreshNavigation()
	}
}

func (s *Shell) refreshStatus() {
	s.statusBar.SetText(s.explorer.StatusSummary().Text)
}

func (s *Shell) newNavigation() {
	s.backButton = widget.NewButton("Back", func() {
		s.navigate(func(ctx context.Context) ([]core.Entry, error) { return s.explorer.Back(ctx) })
	})
	s.forwardButton = widget.NewButton("Forward", func() {
		s.navigate(func(ctx context.Context) ([]core.Entry, error) { return s.explorer.Forward(ctx) })
	})
	s.upButton = widget.NewButton("Up", func() {
		s.navigate(func(ctx context.Context) ([]core.Entry, error) { return s.explorer.Up(ctx) })
	})
	s.treeButton = widget.NewButton("Hide tree", s.toggleTree)
	s.selectButton = widget.NewButton("Select all", s.toggleSelectAll)
	s.previewToggleButton = widget.NewButton("Hide preview", s.togglePreview)
	s.navBar = container.NewHBox()
}

func (s *Shell) newTree() *widget.Tree {
	tree := widget.NewTree(
		func(id widget.TreeNodeID) []widget.TreeNodeID { return s.childFolderIDs(string(id)) },
		func(id widget.TreeNodeID) bool {
			if id == "" {
				return true
			}
			return len(s.childFolderIDs(string(id))) > 0
		},
		func(bool) fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TreeNodeID, _ bool, object fyne.CanvasObject) {
			label := object.(*widget.Label)
			if id == "" {
				label.SetText("")
				return
			}
			label.SetText(s.folderName(string(id)))
		},
	)
	tree.OnSelected = func(id widget.TreeNodeID) {
		if id == "" {
			return
		}
		s.navigateTo(string(id))
	}
	return tree
}

func (s *Shell) childFolderIDs(id string) []widget.TreeNodeID {
	folder := id
	if folder == "" {
		folder = s.explorer.CurrentFolder()
	}
	if children, ok := s.treeChildren[folder]; ok {
		return children
	}
	nodes, err := s.explorer.ChildFolders(s.ctx, folder)
	if err != nil {
		log.Printf("list folder tree children of %q: %v", folder, err)
		s.treeChildren[folder] = nil
		return nil
	}
	children := make([]widget.TreeNodeID, 0, len(nodes))
	for _, node := range nodes {
		children = append(children, widget.TreeNodeID(node.Path))
		s.treeNames[node.Path] = node.Name
	}
	s.treeChildren[folder] = children
	return children
}

func (s *Shell) folderName(folder string) string {
	if name, ok := s.treeNames[folder]; ok {
		return name
	}
	return path.Base(folder)
}

func (s *Shell) refreshNavigation() {
	objects := []fyne.CanvasObject{s.backButton, s.forwardButton, s.upButton, widget.NewSeparator(), s.treeButton, s.selectButton, s.previewToggleButton}
	for _, crumb := range s.explorer.Breadcrumbs() {
		target := crumb.Path
		objects = append(objects, widget.NewButton(crumb.Name, func() { s.navigateTo(target) }))
	}
	s.navBar.Objects = objects
	s.navBar.Refresh()
	setState(s.backButton, s.explorer.CanBack())
	setState(s.forwardButton, s.explorer.CanForward())
	setState(s.upButton, s.explorer.CanUp())
	setState(s.selectButton, len(s.entries) > 0)
	if len(s.entries) > 0 && len(s.explorer.Selection()) == len(s.entries) {
		s.selectButton.SetText("Clear selection")
	} else {
		s.selectButton.SetText("Select all")
	}
}

// selectionModifier reads the keys held during a table click. The headless
// software driver does not implement desktop.Driver, so it reports no
// modifiers there; the Select all button still offers multi-selection.
func selectionModifier() fyne.KeyModifier {
	application := fyne.CurrentApp()
	if application == nil {
		return 0
	}
	driver, ok := application.Driver().(desktop.Driver)
	if !ok {
		return 0
	}
	return driver.CurrentKeyModifiers()
}

func setState(button *widget.Button, enabled bool) {
	if enabled {
		button.Enable()
	} else {
		button.Disable()
	}
}

func (s *Shell) toggleTree() {
	s.treeShown = !s.treeShown
	if s.treeShown {
		s.split.Leading = s.tree
		s.treeButton.SetText("Hide tree")
	} else {
		s.split.Leading = nil
		s.treeButton.SetText("Show tree")
	}
	s.split.Refresh()
}

// toggleSelectAll selects every Entry in the current Folder, or clears the
// selection when all are already selected. It makes the Pile preview reachable
// without a pointer driver that reports Ctrl-click modifiers.
func (s *Shell) toggleSelectAll() {
	selected := s.explorer.Selection()
	if len(selected) == len(s.entries) && len(s.entries) > 0 {
		selected = s.explorer.SetSelection(nil)
	} else {
		paths := make([]string, 0, len(s.entries))
		for _, entry := range s.entries {
			paths = append(paths, entry.Path)
		}
		selected = s.explorer.SetSelection(paths)
	}
	if len(selected) == 0 {
		s.previewSeq.Add(1)
		s.clearPreview()
	} else {
		s.focusSelection(selected, s.photoFolderFor(selected[0]))
	}
	s.refreshNavigation()
}

func (s *Shell) navigateTo(folder string) {
	s.navigate(func(ctx context.Context) ([]core.Entry, error) { return s.explorer.Navigate(ctx, folder) })
}

func (s *Shell) navigate(action func(context.Context) ([]core.Entry, error)) {
	seq := s.navSeq.Add(1)
	go func() {
		entries, err := action(s.ctx)
		fyne.Do(func() {
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					log.Printf("navigate: %v", err)
				}
				return
			}
			if seq != s.navSeq.Load() {
				return
			}
			s.entries = entries
			s.status.SetText(s.explorer.Status())
			s.previewSeq.Add(1)
			s.clearPreview()
			s.table.UnselectAll()
			s.table.Refresh()
			s.refreshStatus()
			s.treeChildren = make(map[string][]widget.TreeNodeID)
			s.treeNames = make(map[string]string)
			s.tree.Refresh()
			s.refreshNavigation()
		})
	}()
}

// Status returns the non-modal metadata status message.
func (s *Shell) Status() string {
	return s.status.Text
}

func (s *Shell) updateCell(id widget.TableCellID, label *widget.Label) {
	if id.Row < 0 || id.Row >= len(s.entries) || id.Col < 0 || id.Col >= len(core.AllMetadataFields) {
		label.SetText("")
		return
	}
	label.SetText(s.entries[id.Row].Metadata.FieldText(core.AllMetadataFields[id.Col]))
}
