package ui

import (
	"context"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// folderDropLabel is the label used for Folder rows in the detail list and for
// Folder nodes in the tree. Fyne has no per-widget drop interface, so a label
// that implements desktop.Mouseable acts as a drop target for in-app drags.
// The hover callback also lets a window-level external drop find the Folder
// under the pointer; when there is none, the current Folder receives the drop.
type folderDropLabel struct {
	*widget.Label
	folder  string
	onDrop  func(string)
	onHover func(string)
}

func newFolderDropLabel(onDrop, onHover func(string)) *folderDropLabel {
	label := &folderDropLabel{
		Label:   widget.NewLabel(""),
		onDrop:  onDrop,
		onHover: onHover,
	}
	label.ExtendBaseWidget(label)
	return label
}

func (l *folderDropLabel) MouseUp(*desktop.MouseEvent) {
	if l.folder == "" || l.onDrop == nil {
		return
	}
	l.onDrop(l.folder)
}

func (l *folderDropLabel) MouseIn(*desktop.MouseEvent) {
	if l.onHover != nil {
		l.onHover(l.folder)
	}
}

func (l *folderDropLabel) MouseMoved(*desktop.MouseEvent) {
	if l.onHover != nil {
		l.onHover(l.folder)
	}
}

func (l *folderDropLabel) MouseOut() {
	if l.onHover != nil {
		l.onHover("")
	}
}

// beginDrag records the selected Entries when a drag starts. Fyne's DragEvent
// carries no modifier flags, so Ctrl must be held at mouse-down to copy.
func (s *Shell) beginDrag(modifier fyne.KeyModifier) {
	if s.table.selectedRow < 0 {
		return
	}
	s.dragPaths = s.selectedPaths()
	s.dragCopy = modifier&fyne.KeyModifierControl != 0
	s.dragActive = false
}

func (s *Shell) continueDrag() {
	if len(s.dragPaths) > 0 {
		s.dragActive = true
	}
}

func (s *Shell) endDrag() {
	s.dragPaths = nil
	s.dragCopy = false
	s.dragActive = false
}

// dropOnFolder translates an internal drop into the same core command as
// Paste or the context menu. It does nothing for a plain click or for a drag
// that ended outside a Folder.
func (s *Shell) dropOnFolder(destination string) {
	if destination == "" || !s.dragActive || len(s.dragPaths) == 0 {
		return
	}
	paths, copy := s.dragPaths, s.dragCopy
	s.endDrag()
	s.operate(func(ctx context.Context) ([]core.Entry, error) {
		return s.explorer.Drop(ctx, core.DropIntent{
			SourcePaths: paths,
			Destination: destination,
			Copy:        copy,
		})
	})
}

// setHoverFolder remembers the Folder label under the pointer. Hover events
// are best-effort during an OS drag, so an empty value means the drop lands in
// the current Folder.
func (s *Shell) setHoverFolder(folder string) {
	s.hoverFolder = folder
}

// importDroppedURIs handles files dropped from the desktop or another file
// manager. Only file URIs can cross the FileSystem port; other schemes are
// skipped with a non-modal log message. External drops never move the source.
func (s *Shell) importDroppedURIs(_ fyne.Position, uris []fyne.URI) {
	paths := make([]string, 0, len(uris))
	for _, uri := range uris {
		if uri == nil {
			continue
		}
		if uri.Scheme() != "file" {
			log.Printf("drop: URI scheme %q cannot be imported through the FileSystem port", uri.Scheme())
			continue
		}
		if p := uri.Path(); p != "" {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return
	}
	destination := s.hoverFolder
	if destination == "" {
		destination = s.explorer.CurrentFolder()
	}
	s.operate(func(ctx context.Context) ([]core.Entry, error) {
		return s.explorer.Drop(ctx, core.DropIntent{
			SourcePaths: paths,
			Destination: destination,
			External:    true,
		})
	})
}
