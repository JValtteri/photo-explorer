// Package ui builds the Fyne shell. It reads Entries only through core and
// never touches the operating-system filesystem.
package ui

import (
	"context"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

var detailHeaders = []string{"Name", "Type", "Size"}

// Shell is the single-window detail view for one Folder.
type Shell struct {
	entries []core.Entry
	table   *widget.Table
}

// NewShell opens a start Folder through core and builds its detail view.
func NewShell(ctx context.Context, explorer *core.Explorer, folder string) (*Shell, error) {
	entries, err := explorer.ListFolder(ctx, folder)
	if err != nil {
		return nil, err
	}
	shell := &Shell{entries: entries}
	shell.table = widget.NewTable(
		func() (int, int) { return len(shell.entries), len(detailHeaders) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, object fyne.CanvasObject) {
			shell.updateCell(id, object.(*widget.Label))
		},
	)
	shell.table.ShowHeaderRow = true
	shell.table.CreateHeader = func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.TextStyle.Bold = true
		return label
	}
	shell.table.UpdateHeader = func(id widget.TableCellID, object fyne.CanvasObject) {
		label := object.(*widget.Label)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(detailHeaders) {
			label.SetText(detailHeaders[id.Col])
			return
		}
		label.SetText("")
	}
	shell.table.SetRowHeight(-1, 32)
	shell.table.SetColumnWidth(0, 280)
	shell.table.SetColumnWidth(1, 160)
	shell.table.SetColumnWidth(2, 110)
	return shell, nil
}

// CanvasObject is the content to place in a Fyne window.
func (s *Shell) CanvasObject() fyne.CanvasObject {
	return s.table
}

// Entries returns the Entries currently shown in the detail view.
func (s *Shell) Entries() []core.Entry {
	return append([]core.Entry(nil), s.entries...)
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
