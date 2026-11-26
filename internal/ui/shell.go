// Package ui builds the Fyne shell. It reads Entries only through core and
// never touches the operating-system filesystem.
package ui

import (
	"context"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Shell is the single-window detail view for one Folder.
type Shell struct {
	entries []core.Entry
	table   *widget.Table
	status  *widget.Label
}

// NewShell opens a start Folder through core and builds its detail view. The
// table shows all fifteen Metadata Fields; blank values are rendered as empty
// cells for Folders, Non-photo files and unreadable Photos.
func NewShell(ctx context.Context, explorer *core.Explorer, folder string) (*Shell, error) {
	entries, err := explorer.ListFolder(ctx, folder)
	if err != nil {
		return nil, err
	}
	shell := &Shell{entries: entries}
	shell.table = widget.NewTable(
		func() (int, int) { return len(shell.entries), len(core.AllMetadataFields) },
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
		if id.Row == -1 && id.Col >= 0 && id.Col < len(core.AllMetadataFields) {
			label.SetText(string(core.AllMetadataFields[id.Col]))
			return
		}
		label.SetText("")
	}
	shell.table.SetRowHeight(-1, 32)
	for column := range core.AllMetadataFields {
		width := float32(150)
		if column == 0 {
			width = 240
		}
		shell.table.SetColumnWidth(column, width)
	}

	// A label, never a modal dialog: metadata failures leave fields blank and
	// the user can keep browsing.
	shell.status = widget.NewLabel(explorer.Status())
	shell.status.Wrapping = fyne.TextWrapWord
	return shell, nil
}

// CanvasObject is the content to place in a Fyne window.
func (s *Shell) CanvasObject() fyne.CanvasObject {
	return container.NewBorder(nil, s.status, nil, nil, s.table)
}

// Entries returns the Entries currently shown in the detail view.
func (s *Shell) Entries() []core.Entry {
	return append([]core.Entry(nil), s.entries...)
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
