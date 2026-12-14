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
	fields   []core.MetadataField
	table    *entryTable
	status   *widget.Label
	root     *fyne.Container

	window       fyne.Window
	selectedRows map[int]bool
	anchorRow    int
	dragPaths    []string
	dragCopy     bool
	dragActive   bool
	hoverFolder  string
	pendingPaths []string
	pendingOp    operation
	nameBar      *fyne.Container
	nameLabel    *widget.Label
	nameEntry    *widget.Entry
	nameAction   func(string)
	pendingLabel *widget.Label

	navBar        *fyne.Container
	statusBar     *widget.Label
	backButton    *widget.Button
	forwardButton *widget.Button
	upButton      *widget.Button
	treeButton    *widget.Button
	selectButton  *widget.Button
	prefsButton   *widget.Button
	split         *container.Split
	tree          *widget.Tree

	prefsPanel         fyne.CanvasObject
	bottomPanel        *fyne.Container
	prefsShown         bool
	prefsProfile       core.FolderProfile
	prefsSelectedField core.MetadataField

	treeChildren map[string][]widget.TreeNodeID
	treeNames    map[string]string
	treeShown    bool
	navSeq       atomic.Uint64

	panel *core.PreviewPanel

	previewSplit         *trackingSplit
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
	// previewGate, when set by a test, wraps applying each finished preview
	// so the test can observe it and stop late previews outliving it.
	previewGate func(view core.PreviewView, apply func())
}

// ShellOption configures a Shell. Named options keep the constructor stable
// as the UI gains optional chrome such as the preview panel.
type ShellOption func(*shellSettings)

type shellSettings struct {
	preview *core.PreviewPanel
}

// WithPreviewPanel attaches a core preview panel. Without it the shell still
// works, but shows a placeholder instead of Photo previews.
func WithPreviewPanel(panel *core.PreviewPanel) ShellOption {
	return func(settings *shellSettings) { settings.preview = panel }
}

// NewShell opens a start Folder through core and builds the detail view with
// breadcrumb, history, folder-tree, sorting, preferences and an optional
// collapsible preview panel.
func NewShell(ctx context.Context, explorer *core.Explorer, folder string, options ...ShellOption) (*Shell, error) {
	if fyne.CurrentApp() == nil {
		return nil, errors.New("Fyne app must be created before building the shell")
	}
	settings := shellSettings{}
	for _, option := range options {
		option(&settings)
	}
	entries, err := explorer.Open(ctx, folder)
	if err != nil {
		return nil, err
	}
	preview := settings.preview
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
		fields:       explorer.VisibleFields(),
		prefsProfile: explorer.CurrentProfile(),
		selectedRows: make(map[int]bool),
		anchorRow:    -1,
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
	shell.newNameBar()
	shell.tree = shell.newTree()
	shell.split = container.NewHSplit(shell.tree, shell.table)
	shell.split.Offset = 0.22
	shell.newPreview()
	shell.previewSplit = newTrackingSplit(shell, shell.split, shell.previewContent)
	shell.applyPreviewLayout()
	shell.refreshNavigation()

	// Metadata failures stay non-modal: a status label beside the detail view
	// reports them while blank fields keep the list readable.
	shell.status = widget.NewLabel(explorer.Status())
	shell.status.Wrapping = fyne.TextWrapWord
	shell.prefsPanel = shell.newPreferencesPanel()
	shell.prefsPanel.Hide()
	shell.bottomPanel = container.NewVBox(shell.prefsPanel, shell.status, shell.statusBar)
	shell.root = container.NewBorder(shell.navBar, shell.bottomPanel, nil, nil,
		container.NewBorder(shell.nameBar, nil, nil, nil, shell.previewSplit))
	shell.refreshStatus()
	// Photo metadata arrives after Open returned. Subscribe, then catch up
	// with anything that arrived while the shell was being built.
	explorer.OnMetadataChanged(func(update core.MetadataUpdate) {
		fyne.Do(func() { shell.applyMetadata(update.Changed) })
	})
	shell.applyMetadata(nil)
	return shell, nil
}

// CanvasObject is the content to place in a Fyne window.
func (s *Shell) CanvasObject() fyne.CanvasObject {
	return s.root
}

// Entries returns the Entries currently shown in the detail view.
func (s *Shell) Entries() []core.Entry {
	return append([]core.Entry(nil), s.entries...)
}

func (s *Shell) newTable() {
	detail := widget.NewTable(
		func() (int, int) { return len(s.entries), len(s.fields) },
		func() fyne.CanvasObject {
			return newFolderDropLabel(s.dropOnFolder, s.setHoverFolder)
		},
		func(id widget.TableCellID, object fyne.CanvasObject) {
			s.updateCell(id, object.(*folderDropLabel))
		},
	)
	detail.ShowHeaderRow = true
	detail.CreateHeader = func() fyne.CanvasObject {
		button := widget.NewButton("", nil)
		return button
	}
	detail.UpdateHeader = func(id widget.TableCellID, object fyne.CanvasObject) {
		button := object.(*widget.Button)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(s.fields) {
			field := s.fields[id.Col]
			button.SetText(fieldHeaderText(field, s.explorer.CurrentSort()))
			button.OnTapped = func() { s.sortBy(field) }
			return
		}
		button.SetText("")
		button.OnTapped = nil
	}
	detail.SetRowHeight(-1, entryHeaderHeight)
	s.table = &entryTable{Table: detail, selectedRow: -1}
	s.applyColumnWidths()
	s.table.OnSelected = func(id widget.TableCellID) {
		// Ticket 03 owns selection mechanics (Shift-click ranges). Rendering
		// follows whatever Entries that selection now contains.
		s.selectEntry(id)
		if selected := s.selectedEntries(); len(selected) > 0 {
			s.focusSelection(selected, s.photoFolderFor(selected[0]))
		}
		s.refreshNavigation()
	}
	s.table.OnUnselected = func(widget.TableCellID) {
		s.clearSelection()
		s.clearPreview()
		s.refreshNavigation()
	}
	s.table.onKey = s.handleDetailKey
	s.table.onSecondary = s.showContextMenu
	s.table.onDragStart = s.beginDrag
	s.table.onDragMove = s.continueDrag
	s.table.onDragEnd = s.endDrag
	s.table.onDragDrop = func() { s.dropOnFolder(s.hoverFolder) }
}

func fieldHeaderText(field core.MetadataField, sort core.SortState) string {
	if sort.Direction == core.SortDefault || sort.Field != field {
		return string(field)
	}
	if sort.Direction == core.SortDescending {
		return string(field) + " ↓"
	}
	return string(field) + " ↑"
}

func (s *Shell) sortBy(field core.MetadataField) {
	if err := s.explorer.ClickFieldHeader(s.ctx, field); err != nil {
		log.Printf("sort by %s: %v", field, err)
		return
	}
	s.entries = s.explorer.Entries()
	// Row numbers now refer to different Entries, so drop the old selection
	// and its preview instead of showing metadata for the wrong Photo.
	s.clearSelection()
	s.clearPreview()
	s.table.UnselectAll()
	s.table.Refresh()
}

func (s *Shell) applyColumnWidths() {
	for column, field := range s.fields {
		s.table.SetColumnWidth(column, float32(s.explorer.FieldWidth(field)))
	}
	s.table.Refresh()
}

func (s *Shell) refreshColumns() {
	s.fields = s.explorer.VisibleFields()
	s.applyColumnWidths()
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
	s.prefsButton = widget.NewButton("Preferences", s.togglePreferences)
	s.previewToggleButton = widget.NewButton("Hide preview", s.togglePreview)
	s.pendingLabel = widget.NewLabel("")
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
		func(bool) fyne.CanvasObject {
			return newFolderDropLabel(s.dropOnFolder, s.setHoverFolder)
		},
		func(id widget.TreeNodeID, _ bool, object fyne.CanvasObject) {
			label := object.(*folderDropLabel)
			label.folder = string(id)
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
	objects := []fyne.CanvasObject{
		s.backButton, s.forwardButton, s.upButton, widget.NewSeparator(),
		s.treeButton, s.selectButton, s.prefsButton, s.previewToggleButton, s.pendingLabel,
	}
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
// selection when all are already selected. It keeps ticket 03's row state in
// sync so file operations and the Pile preview see the same selection.
func (s *Shell) toggleSelectAll() {
	if len(s.selectedRows) == len(s.entries) && len(s.entries) > 0 {
		s.clearSelection()
	} else {
		s.selectedRows = make(map[int]bool, len(s.entries))
		for row := range s.entries {
			s.selectedRows[row] = true
		}
		s.anchorRow = -1
		s.syncSelection()
		s.updatePendingLabel()
		s.table.Refresh()
	}
	selected := s.selectedEntries()
	if len(selected) == 0 {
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
			s.applyEntries(entries)
		})
	}()
}

// applyEntries is the single post-navigation and post-operation refresh
// sequence. Every command that replaces the visible Entries uses it so the
// table, status, selection, preview and folder tree cannot drift apart.
func (s *Shell) applyEntries(entries []core.Entry) {
	// Metadata may have arrived between the command returning and this
	// callback; core's current Entries for the same listing are fresher.
	if latest := s.explorer.Entries(); samePaths(latest, entries) {
		entries = latest
	}
	s.entries = entries
	s.clearSelection()
	s.status.SetText(s.explorer.Status())
	s.refreshColumns()
	s.clearPreview()
	s.table.UnselectAll()
	s.table.Refresh()
	s.refreshStatus()
	s.treeChildren = make(map[string][]widget.TreeNodeID)
	s.treeNames = make(map[string]string)
	s.tree.Refresh()
	s.refreshNavigation()
}

// Status returns the non-modal metadata status message.
func (s *Shell) Status() string {
	return s.status.Text
}

func (s *Shell) updateCell(id widget.TableCellID, label *folderDropLabel) {
	label.folder = ""
	if id.Row < 0 || id.Row >= len(s.entries) || id.Col < 0 || id.Col >= len(s.fields) {
		label.SetText("")
		return
	}
	entry := s.entries[id.Row]
	// Only the Name cell of a Folder is a drop target: Files cannot receive a
	// drop, and repeating the target across columns would be confusing. The
	// Name Field may be hidden or reordered by the column profile.
	if s.fields[id.Col] == core.NameField && entry.Kind == core.FolderKind {
		label.folder = entry.Path
	}
	label.SetText(entry.Metadata.FieldText(s.fields[id.Col]))
}
