package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type operation uint8

const (
	operationNone operation = iota
	operationCopy
	operationMove
)

// entryHeaderHeight matches the header row height set in newTable. Drags
// starting above it resize columns and must not start an Entry drag.
const entryHeaderHeight = 36

// entryTable adds right-click, Delete/F2 handling and in-app drag tracking to
// the detail view. It delegates every other gesture to Fyne's Table so
// browsing still works.
type entryTable struct {
	*widget.Table
	modifier    fyne.KeyModifier
	selectedRow int
	onSecondary func(widget.TableCellID, fyne.Position)
	onKey       func(*fyne.KeyEvent) bool
	onDragStart func(fyne.KeyModifier)
	onDragMove  func()
	onDragEnd   func()
	onDragDrop  func()
}

func (t *entryTable) MouseDown(event *desktop.MouseEvent) {
	t.modifier = event.Modifier
	if event.Button == desktop.MouseButtonSecondary {
		// Right-click selects the Entry under the pointer before the menu opens.
		t.Table.Tapped(&event.PointEvent)
		if t.onSecondary != nil {
			t.onSecondary(widget.TableCellID{Row: t.selectedRow, Col: 0}, event.AbsolutePosition)
		}
		return
	}
	t.Table.MouseDown(event)
	// Fyne reports the modifier on mouse-down but not on DragEvent. Capturing
	// it here is what makes Ctrl-drag copy possible.
	if event.Button == desktop.MouseButtonPrimary && event.Position.Y >= entryHeaderHeight && t.onDragStart != nil {
		t.onDragStart(event.Modifier)
	}
}

// Dragged keeps Fyne's column and row resizing intact while marking that an
// Entry drag is in progress.
func (t *entryTable) Dragged(event *fyne.DragEvent) {
	t.Table.Dragged(event)
	if t.onDragMove != nil {
		t.onDragMove()
	}
}

func (t *entryTable) DragEnd() {
	t.Table.DragEnd()
	if t.onDragEnd != nil {
		t.onDragEnd()
	}
}

// MouseUp runs before DragEnd. Fyne delivers mouse-up during a drag to the
// dragged object rather than to the widget under the pointer, so the target is
// read from the Folder label's hover callback.
func (t *entryTable) MouseUp(*desktop.MouseEvent) {
	if t.onDragDrop != nil {
		t.onDragDrop()
	}
}

func (t *entryTable) TypedKey(event *fyne.KeyEvent) {
	if t.onKey != nil && t.onKey(event) {
		return
	}
	t.Table.TypedKey(event)
}

// selectedRow is updated by the Table's OnSelected callback.
func (s *Shell) selectEntry(id widget.TableCellID) {
	if id.Row < 0 || id.Row >= len(s.entries) {
		return
	}
	s.table.selectedRow = id.Row
	if s.table.modifier&fyne.KeyModifierShift != 0 && s.anchorRow >= 0 {
		low, high := s.anchorRow, id.Row
		if low > high {
			low, high = high, low
		}
		for row := low; row <= high; row++ {
			if row < len(s.entries) {
				s.selectedRows[row] = true
			}
		}
	} else {
		s.selectedRows = map[int]bool{id.Row: true}
	}
	s.table.modifier = 0
	s.anchorRow = id.Row
	s.updatePendingLabel()
	s.syncSelection()
}

func (s *Shell) syncSelection() {
	paths := s.selectedPaths()
	if len(paths) == 0 {
		s.explorer.SetSelection(nil)
		return
	}
	s.explorer.SetSelection(paths)
}

func (s *Shell) clearSelection() {
	s.selectedRows = make(map[int]bool)
	s.anchorRow = -1
	s.table.selectedRow = -1
	s.hoverFolder = ""
	s.syncSelection()
}

func (s *Shell) selectedEntries() []core.Entry {
	rows := make([]int, 0, len(s.selectedRows))
	for row := range s.selectedRows {
		if row >= 0 && row < len(s.entries) {
			rows = append(rows, row)
		}
	}
	sort.Ints(rows)
	selected := make([]core.Entry, 0, len(rows))
	for _, row := range rows {
		selected = append(selected, s.entries[row])
	}
	return selected
}

func (s *Shell) selectedPaths() []string {
	selected := s.selectedEntries()
	paths := make([]string, 0, len(selected))
	for _, entry := range selected {
		paths = append(paths, entry.Path)
	}
	return paths
}

func (s *Shell) newNameBar() {
	s.nameLabel = widget.NewLabel("")
	s.nameEntry = widget.NewEntry()
	s.nameEntry.OnSubmitted = func(string) { s.commitName() }
	s.nameBar = container.NewHBox(s.nameLabel, s.nameEntry,
		widget.NewButton("OK", s.commitName),
		widget.NewButton("Cancel", s.hideNameBar))
	s.nameBar.Hide()
}

// promptName opens an inline, non-modal name editor.
func (s *Shell) promptName(label, initial string, action func(string)) {
	s.nameLabel.SetText(label)
	s.nameEntry.SetText(initial)
	s.nameAction = action
	s.nameBar.Show()
	if s.window != nil {
		s.window.Canvas().Focus(s.nameEntry)
	}
}

func (s *Shell) hideNameBar() {
	s.nameAction = nil
	s.nameBar.Hide()
}

func (s *Shell) commitName() {
	action := s.nameAction
	name := strings.TrimSpace(s.nameEntry.Text)
	s.hideNameBar()
	if action != nil && name != "" {
		action(name)
	}
}

func (s *Shell) newFolder() {
	s.promptName("New Folder:", "", func(name string) {
		s.operate(func(ctx context.Context) ([]core.Entry, error) {
			return s.explorer.CreateFolder(ctx, name)
		})
	})
}

func (s *Shell) newFile() {
	s.promptName("New File:", "", func(name string) {
		s.operate(func(ctx context.Context) ([]core.Entry, error) {
			return s.explorer.CreateFile(ctx, name)
		})
	})
}

func (s *Shell) renameSelected() {
	selected := s.selectedEntries()
	if len(selected) != 1 {
		return
	}
	entry := selected[0]
	s.promptName("Rename:", entry.Name, func(name string) {
		s.operate(func(ctx context.Context) ([]core.Entry, error) {
			return s.explorer.Rename(ctx, entry.Path, name)
		})
	})
}

// armOperation puts the selected Entries on an in-app clipboard. The user then
// navigates to the destination Folder and pastes there; no modal dialog is
// needed for a routine Copy or Move.
func (s *Shell) armOperation(op operation) {
	paths := s.selectedPaths()
	if len(paths) == 0 {
		return
	}
	s.pendingOp = op
	s.pendingPaths = paths
	s.updatePendingLabel()
}

func (s *Shell) pasteHere() {
	if s.pendingOp == operationNone || len(s.pendingPaths) == 0 {
		return
	}
	op, paths := s.pendingOp, s.pendingPaths
	destination := s.explorer.CurrentFolder()
	s.clearPending()
	s.operate(func(ctx context.Context) ([]core.Entry, error) {
		if op == operationMove {
			return s.explorer.Move(ctx, paths, destination)
		}
		return s.explorer.Copy(ctx, paths, destination)
	})
}

func (s *Shell) clearPending() {
	s.pendingOp = operationNone
	s.pendingPaths = nil
	s.updatePendingLabel()
}

func (s *Shell) updatePendingLabel() {
	if s.pendingLabel == nil {
		return
	}
	if s.pendingOp == operationNone {
		s.pendingLabel.SetText("")
		return
	}
	verb := "Copy"
	if s.pendingOp == operationMove {
		verb = "Move"
	}
	s.pendingLabel.SetText(fmt.Sprintf("%s %d Entries — choose destination, then Ctrl+V", verb, len(s.pendingPaths)))
}

func (s *Shell) deleteSelected() {
	paths := s.selectedPaths()
	if len(paths) == 0 {
		return
	}
	s.operate(func(ctx context.Context) ([]core.Entry, error) {
		return s.explorer.Delete(ctx, paths, s.confirmPermanentDelete)
	})
}

// confirmPermanentDelete is the only modal dialog in the app: it appears only
// when XDG trash is unavailable and a deletion would therefore be permanent.
func (s *Shell) confirmPermanentDelete(warning string, paths []string) bool {
	if s.window == nil {
		return false
	}
	confirmed := make(chan bool, 1)
	fyne.Do(func() {
		message := fmt.Sprintf("%s\n\n%d Entries will be deleted.", warning, len(paths))
		dialog.ShowConfirm("Permanent deletion", message, func(ok bool) {
			confirmed <- ok
		}, s.window)
	})
	return <-confirmed
}

func (s *Shell) showContextMenu(id widget.TableCellID, position fyne.Position) {
	if s.window == nil {
		return
	}
	if id.Row >= 0 && id.Row < len(s.entries) && len(s.selectedRows) == 0 {
		s.selectedRows[id.Row] = true
	}
	single := len(s.selectedEntries()) == 1
	menu := fyne.NewMenu("Entry",
		fyne.NewMenuItem("New Folder (Ctrl+Shift+N)", s.newFolder),
		fyne.NewMenuItem("New File (Ctrl+Shift+F)", s.newFile),
		fyne.NewMenuItemSeparator(),
		&fyne.MenuItem{Label: "Rename (F2)", Action: s.renameSelected, Disabled: !single},
		&fyne.MenuItem{Label: "Copy to… (Ctrl+C)", Action: func() { s.armOperation(operationCopy) }, Disabled: len(s.selectedRows) == 0},
		&fyne.MenuItem{Label: "Move to… (Ctrl+X)", Action: func() { s.armOperation(operationMove) }, Disabled: len(s.selectedRows) == 0},
		&fyne.MenuItem{Label: "Paste here (Ctrl+V)", Action: s.pasteHere, Disabled: s.pendingOp == operationNone},
		fyne.NewMenuItemSeparator(),
		&fyne.MenuItem{Label: "Delete to trash (Delete)", Action: s.deleteSelected, Disabled: len(s.selectedRows) == 0},
	)
	widget.ShowPopUpMenuAtPosition(menu, s.window.Canvas(), position)
}

// AttachWindow registers keyboard shortcuts and enables destructive dialogs.
// It is called by the composition root after the window exists.
func (s *Shell) AttachWindow(window fyne.Window) {
	s.SetWindow(window)
	canvas := window.Canvas()
	canvas.AddShortcut(&fyne.ShortcutCopy{}, func(fyne.Shortcut) { s.armOperation(operationCopy) })
	canvas.AddShortcut(&fyne.ShortcutCut{}, func(fyne.Shortcut) { s.armOperation(operationMove) })
	canvas.AddShortcut(&fyne.ShortcutPaste{}, func(fyne.Shortcut) { s.pasteHere() })
	canvas.AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyN,
		Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift,
	}, func(fyne.Shortcut) { s.newFolder() })
	canvas.AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyF,
		Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift,
	}, func(fyne.Shortcut) { s.newFile() })
	// Fyne only reports OS drops at window level. Entries are never given an
	// exportable drag payload, so dragging them out of the app is not exposed.
	window.SetOnDropped(func(position fyne.Position, uris []fyne.URI) {
		fyne.Do(func() { s.importDroppedURIs(position, uris) })
	})
}

func (s *Shell) handleDetailKey(event *fyne.KeyEvent) bool {
	switch event.Name {
	case fyne.KeyDelete:
		s.deleteSelected()
		return true
	case fyne.KeyF2:
		s.renameSelected()
		return true
	}
	return false
}

// operate runs a core command off the UI thread and refreshes the detail view
// with the Entries returned by core. Stale results are discarded.
func (s *Shell) operate(action func(context.Context) ([]core.Entry, error)) {
	seq := s.navSeq.Add(1)
	go func() {
		entries, err := action(s.ctx)
		fyne.Do(func() {
			if err != nil {
				if !errors.Is(err, core.ErrDeleteCancelled) {
					log.Printf("organise Entries: %v", err)
				}
				return
			}
			if seq != s.navSeq.Load() {
				return
			}
			s.entries = entries
			s.clearSelection()
			s.status.SetText(s.explorer.Status())
			s.refreshColumns()
			s.previewSeq.Add(1)
			s.clearPreview()
			s.table.Refresh()
			s.refreshStatus()
			s.treeChildren = make(map[string][]widget.TreeNodeID)
			s.treeNames = make(map[string]string)
			s.tree.Refresh()
			s.refreshNavigation()
		})
	}()
}
