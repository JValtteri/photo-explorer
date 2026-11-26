package ui

import (
	"context"
	"fmt"
	"log"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// SetWindow gives the shell access to the window size so a stored pixel width
// can be converted to a Split offset, and a dragged divider back to pixels.
func (s *Shell) SetWindow(window fyne.Window) {
	s.window = window
}

func (s *Shell) newPreview() {
	s.previewImage = canvas.NewImageFromResource(nil)
	s.previewImage.FillMode = canvas.ImageFillContain
	s.previewImage.SetMinSize(fyne.NewSize(220, 160))
	s.previewImage.Hide()
	s.previewPlaceholder = widget.NewLabel("No preview available")
	s.previewPlaceholder.Alignment = fyne.TextAlignCenter

	s.previewFields = widget.NewLabel("")
	s.previewFields.Wrapping = fyne.TextWrapWord
	s.previewStatus = widget.NewLabel("")
	s.previewStatus.Wrapping = fyne.TextWrapWord

	s.previewDevelopButton = widget.NewButton("Develop RAW", s.developFocusedPreview)
	s.previewFieldsButton = widget.NewButton("Configure fields", s.togglePreviewConfig)
	header := container.NewHBox(widget.NewLabel("Preview"), s.previewDevelopButton, s.previewFieldsButton)

	s.previewConfig = container.NewVBox()
	s.previewConfig.Hide()
	imageArea := container.NewStack(s.previewImage, s.previewPlaceholder)
	details := container.NewVSplit(imageArea, container.NewVScroll(s.previewFields))
	details.Offset = 0.6
	bottom := container.NewVBox(s.previewConfig, s.previewStatus)
	s.previewContent = container.NewBorder(header, bottom, nil, nil, details)
	s.rebuildPreviewConfig(false)
}

func (s *Shell) applyPreviewLayout() {
	if s.panel.Open() {
		s.previewSplit.Leading = s.split
		s.previewSplit.Trailing = s.previewContent
		s.previewSplit.Offset = s.previewOffset(s.panel.Width())
		s.previewToggleButton.SetText("Hide preview")
	} else {
		s.previewSplit.Leading = s.split
		s.previewSplit.Trailing = nil
		s.previewSplit.Offset = 1
		s.previewToggleButton.SetText("Show preview")
	}
	s.previewSplit.Refresh()
}

func (s *Shell) togglePreview() {
	open := !s.panel.Open()
	if !open {
		// Capture the dragged width before removing the divider.
		s.syncPreviewWidth()
	}
	if err := s.panel.SetOpen(context.Background(), open); err != nil {
		log.Printf("save preview panel state: %v", err)
	}
	s.applyPreviewLayout()
}

func (s *Shell) previewTotalWidth() float64 {
	if s.window != nil {
		if size := s.window.Canvas().Size(); size.Width > 0 {
			return float64(size.Width)
		}
	}
	return 900 // nominal width before a window is attached
}

func (s *Shell) previewOffset(width float32) float64 {
	offset := 1 - float64(width)/s.previewTotalWidth()
	if offset < 0.4 {
		offset = 0.4
	}
	if offset > 0.9 {
		offset = 0.9
	}
	return offset
}

func (s *Shell) syncPreviewWidth() {
	if s.previewSplit.Trailing == nil {
		return
	}
	width := float32((1 - s.previewSplit.Offset) * s.previewTotalWidth())
	if err := s.panel.SetWidth(context.Background(), width); err != nil {
		log.Printf("save preview panel width: %v", err)
	}
}

func (s *Shell) focusEntry(id widget.TableCellID) {
	if id.Row < 0 || id.Row >= len(s.entries) {
		return
	}
	entry := s.entries[id.Row]
	photoFolder := s.photoFolderFor(entry)
	seq := s.previewSeq.Add(1)
	go func() {
		view := s.panel.Focus(s.ctx, entry, photoFolder)
		fyne.Do(func() {
			if seq == s.previewSeq.Load() {
				s.updatePreview(view)
			}
		})
	}()
}

func (s *Shell) developFocusedPreview() {
	seq := s.previewSeq.Add(1)
	go func() {
		view := s.panel.Develop(s.ctx)
		fyne.Do(func() {
			if seq == s.previewSeq.Load() {
				s.updatePreview(view)
			}
		})
	}()
}

// photoFolderFor selects the preview profile. A focused Folder carries its own
// classification; a File uses the classification of the Folder being browsed.
func (s *Shell) photoFolderFor(entry core.Entry) bool {
	if entry.Kind == core.FolderKind {
		return entry.IsPhotoFolder
	}
	for _, candidate := range s.entries {
		if candidate.Kind == core.FolderKind && candidate.IsPhotoFolder {
			return true
		}
	}
	return false
}

func (s *Shell) updatePreview(view core.PreviewView) {
	if len(view.Image.Data) > 0 {
		s.previewImage.Resource = fyne.NewStaticResource("preview.jpg", append([]byte(nil), view.Image.Data...))
		s.previewImage.Refresh()
		s.previewImage.Show()
		s.previewPlaceholder.Hide()
	} else {
		s.previewImage.Resource = nil
		s.previewImage.Refresh()
		s.previewImage.Hide()
		s.previewPlaceholder.Show()
	}
	s.previewFields.SetText(previewFieldText(view.Fields))
	s.previewStatus.SetText(view.Status)
	setState(s.previewDevelopButton, core.IsRawName(view.Entry.Name) && view.Mode != core.PreviewDeveloped)
	if s.previewPhotoProfile != view.PhotoFolder {
		s.previewPhotoProfile = view.PhotoFolder
		s.rebuildPreviewConfig(view.PhotoFolder)
	}
}

func (s *Shell) clearPreview() {
	s.previewImage.Resource = nil
	s.previewImage.Refresh()
	s.previewImage.Hide()
	s.previewPlaceholder.Show()
	s.previewFields.SetText("")
	s.previewStatus.SetText("")
	setState(s.previewDevelopButton, false)
}

func previewFieldText(fields []core.PreviewField) string {
	if len(fields) == 0 {
		return "No fields configured"
	}
	var text strings.Builder
	for _, field := range fields {
		fmt.Fprintf(&text, "%s: %s\n", field.Name, field.Text)
	}
	return strings.TrimRight(text.String(), "\n")
}

func (s *Shell) togglePreviewConfig() {
	if s.previewConfig.Visible() {
		s.previewConfig.Hide()
	} else {
		s.previewConfig.Show()
	}
	s.previewConfig.Refresh()
}

func (s *Shell) rebuildPreviewConfig(photoFolder bool) {
	selected := s.panel.Fields(photoFolder)
	rows := make([]fyne.CanvasObject, 0, len(core.AllMetadataFields))
	for _, field := range core.AllMetadataFields {
		name := field
		check := widget.NewCheck(string(name), nil)
		// Set the field directly: SetChecked fires OnChanged and would treat a
		// render of the current list as a user edit.
		check.Checked = containsField(selected, name)
		check.OnChanged = func(on bool) {
			s.changePreviewField(photoFolder, name, on)
		}
		up := widget.NewButton("↑", func() { s.movePreviewField(photoFolder, name, -1) })
		down := widget.NewButton("↓", func() { s.movePreviewField(photoFolder, name, 1) })
		rows = append(rows, container.NewHBox(check, up, down))
	}
	s.previewConfig.Objects = rows
	s.previewConfig.Refresh()
}

func (s *Shell) changePreviewField(photoFolder bool, field core.MetadataField, add bool) {
	ctx := context.Background()
	var err error
	if add {
		err = s.panel.AddField(ctx, photoFolder, field)
	} else {
		err = s.panel.RemoveField(ctx, photoFolder, field)
	}
	if err != nil {
		log.Printf("configure preview fields: %v", err)
		return
	}
	s.rebuildPreviewConfig(photoFolder)
	s.updatePreview(s.panel.View())
}

func (s *Shell) movePreviewField(photoFolder bool, field core.MetadataField, delta int) {
	if err := s.panel.MoveField(context.Background(), photoFolder, field, delta); err != nil {
		log.Printf("reorder preview fields: %v", err)
		return
	}
	s.rebuildPreviewConfig(photoFolder)
	s.updatePreview(s.panel.View())
}

func containsField(fields []core.MetadataField, field core.MetadataField) bool {
	for _, candidate := range fields {
		if candidate == field {
			return true
		}
	}
	return false
}
