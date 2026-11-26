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
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

var detailHeaders = []string{"Name", "Type", "Size"}

// Shell is the single-window detail view for one Folder. Navigation chrome
// turns user gestures into core commands; all browsing still happens through
// the core FileSystem port.
type Shell struct {
	ctx      context.Context
	explorer *core.Explorer
	entries  []core.Entry
	table    *entryTable

	window       fyne.Window
	selectedRows map[int]bool
	anchorRow    int
	pendingPaths []string
	pendingOp    operation
	nameBar      *fyne.Container
	nameLabel    *widget.Label
	nameEntry    *widget.Entry
	nameAction   func(string)
	pendingLabel *widget.Label

	navBar        *fyne.Container
	backButton    *widget.Button
	forwardButton *widget.Button
	upButton      *widget.Button
	treeButton    *widget.Button
	split         *container.Split
	tree          *widget.Tree

	treeChildren map[string][]widget.TreeNodeID
	treeNames    map[string]string
	treeShown    bool
	navSeq       atomic.Uint64
}

// NewShell opens a start Folder through core and builds its detail view with
// breadcrumb, history and folder-tree navigation.
func NewShell(ctx context.Context, explorer *core.Explorer, folder string) (*Shell, error) {
	entries, err := explorer.Open(ctx, folder)
	if err != nil {
		return nil, err
	}
	shell := &Shell{
		ctx:          ctx,
		explorer:     explorer,
		entries:      entries,
		selectedRows: make(map[int]bool),
		anchorRow:    -1,
		treeChildren: make(map[string][]widget.TreeNodeID),
		treeNames:    make(map[string]string),
		treeShown:    true,
	}
	shell.newTable()
	shell.newNavigation()
	shell.newNameBar()
	shell.tree = shell.newTree()
	shell.split = container.NewHSplit(shell.tree, shell.table)
	shell.split.Offset = 0.22
	shell.refreshNavigation()
	return shell, nil
}

// CanvasObject is the content to place in a Fyne window.
func (s *Shell) CanvasObject() fyne.CanvasObject {
	return container.NewBorder(s.navBar, nil, nil, nil,
		container.NewBorder(s.nameBar, nil, nil, nil, s.split))
}

// Entries returns the Entries currently shown in the detail view.
func (s *Shell) Entries() []core.Entry {
	return append([]core.Entry(nil), s.entries...)
}

func (s *Shell) newTable() {
	detail := widget.NewTable(
		func() (int, int) { return len(s.entries), len(detailHeaders) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, object fyne.CanvasObject) {
			s.updateCell(id, object.(*widget.Label))
		},
	)
	detail.ShowHeaderRow = true
	detail.CreateHeader = func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.TextStyle.Bold = true
		return label
	}
	detail.UpdateHeader = func(id widget.TableCellID, object fyne.CanvasObject) {
		label := object.(*widget.Label)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(detailHeaders) {
			label.SetText(detailHeaders[id.Col])
			return
		}
		label.SetText("")
	}
	detail.SetRowHeight(-1, 32)
	detail.SetColumnWidth(0, 280)
	detail.SetColumnWidth(1, 160)
	detail.SetColumnWidth(2, 110)
	s.table = &entryTable{Table: detail, selectedRow: -1}
	s.table.OnSelected = s.selectEntry
	s.table.onKey = s.handleDetailKey
	s.table.onSecondary = s.showContextMenu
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
	objects := []fyne.CanvasObject{s.backButton, s.forwardButton, s.upButton, widget.NewSeparator(), s.treeButton, s.pendingLabel}
	for _, crumb := range s.explorer.Breadcrumbs() {
		target := crumb.Path
		objects = append(objects, widget.NewButton(crumb.Name, func() { s.navigateTo(target) }))
	}
	s.navBar.Objects = objects
	s.navBar.Refresh()
	setState(s.backButton, s.explorer.CanBack())
	setState(s.forwardButton, s.explorer.CanForward())
	setState(s.upButton, s.explorer.CanUp())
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
			s.selectedRows = make(map[int]bool)
			s.anchorRow = -1
			s.table.selectedRow = -1
			s.table.Refresh()
			s.treeChildren = make(map[string][]widget.TreeNodeID)
			s.treeNames = make(map[string]string)
			s.tree.Refresh()
			s.refreshNavigation()
		})
	}()
}

func (s *Shell) updateCell(id widget.TableCellID, label *widget.Label) {
	if id.Row < 0 || id.Row >= len(s.entries) {
		label.SetText("")
		return
	}
	entry := s.entries[id.Row]
	switch id.Col {
	case 0:
		label.SetText(entry.Name)
	case 1:
		label.SetText(entry.Type)
	case 2:
		label.SetText(entry.SizeText)
	default:
		label.SetText("")
	}
}
