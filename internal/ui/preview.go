package ui

import (
	"context"
	"fmt"
	"log"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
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
	s.previewPile = container.NewVBox()
	s.previewPile.Hide()

	s.previewFields = widget.NewLabel("")
	s.previewFields.Wrapping = fyne.TextWrapWord
	s.previewStatus = widget.NewLabel("")
	s.previewStatus.Wrapping = fyne.TextWrapWord

	s.previewDevelopButton = widget.NewButton("Develop RAW", s.developFocusedPreview)
	s.previewFieldsButton = widget.NewButton("Configure fields", s.togglePreviewConfig)
	header := container.NewHBox(widget.NewLabel("Preview"), s.previewDevelopButton, s.previewFieldsButton)

	s.previewConfig = container.NewVBox()
	s.previewConfig.Hide()
	imageArea := container.NewStack(s.previewImage, s.previewPlaceholder, s.previewPile)
	details := container.NewVSplit(imageArea, container.NewVScroll(s.previewFields))
	details.Offset = 0.6
	bottom := container.NewVBox(s.previewConfig, s.previewStatus)
	s.previewContent = container.NewBorder(header, bottom, nil, nil, details)
	s.rebuildPreviewConfig(false)
}

func (s *Shell) applyPreviewLayout() {
	if s.panel.Open() {
		s.previewContent.Show()
		s.previewSplit.setLayout(s.split, s.previewContent, s.previewOffset(s.panel.Width()))
		s.previewToggleButton.SetText("Hide preview")
	} else {
		// Keep the trailing object in the Split but hide it: Fyne's split
		// renderer expects two objects and a nil child panics on refresh.
		s.previewContent.Hide()
		s.previewSplit.setLayout(s.split, s.previewContent, 1)
		s.previewToggleButton.SetText("Show preview")
	}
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
	s.storePreviewWidthFromOffset(s.previewSplit.Offset)
}

// storePreviewWidthFromOffset converts the divider's current offset into the
// panel's persisted pixel width. It is called on every drag/resize refresh.
func (s *Shell) storePreviewWidthFromOffset(offset float64) {
	width := float32((1 - offset) * s.previewTotalWidth())
	if err := s.panel.SetWidth(s.ctx, width); err != nil {
		log.Printf("save preview panel width: %v", err)
	}
}

// previewResult hands a core render to the Fyne event loop. Core owns the
// worker pool, generation and cancellation; the UI only applies the result.
func (s *Shell) previewResult() func(core.PreviewView) {
	return func(view core.PreviewView) {
		fyne.Do(func() { s.updatePreview(view) })
	}
}

// focusSelection schedules one Entry as a single preview or several Entries
// as a Pile preview. The newest request cancels earlier work inside core.
func (s *Shell) focusSelection(entries []core.Entry, photoFolder bool) {
	if len(entries) == 0 {
		return
	}
	done := s.previewResult()
	if len(entries) == 1 {
		s.panel.FocusAsync(s.ctx, entries[0], photoFolder, done)
	} else {
		s.panel.FocusSelectionAsync(s.ctx, entries, photoFolder, done)
	}
}

func (s *Shell) developFocusedPreview() {
	s.panel.DevelopAsync(s.ctx, s.previewResult())
}

// photoFolderFor selects the preview profile from classification supplied by
// core. A focused Folder carries its own flag; a File uses the current
// Folder's core classification rather than re-deriving it from Entries.
func (s *Shell) photoFolderFor(entry core.Entry) bool {
	if entry.Kind == core.FolderKind {
		return entry.IsPhotoFolder
	}
	return s.explorer.IsPhotoFolder()
}

func (s *Shell) updatePreview(view core.PreviewView) {
	if view.Pile != nil {
		s.previewImage.Hide()
		s.previewPlaceholder.Hide()
		s.renderPile(view.Pile)
		s.previewPile.Show()
	} else {
		s.previewPile.Hide()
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
	}
	s.previewFields.SetText(previewFieldText(view.Fields))
	s.previewStatus.SetText(view.Status)
	setState(s.previewDevelopButton, view.Pile == nil &&
		core.IsRawName(view.Entry.Name) && view.Mode != core.PreviewDeveloped)
	if s.previewPhotoProfile != view.PhotoFolder {
		s.previewPhotoProfile = view.PhotoFolder
		s.rebuildPreviewConfig(view.PhotoFolder)
	}
}

// renderPile lays out the core-built Pile tiles. Decoded Photos show their
// image; every other tile uses the glyph named by core. The UI never decodes
// images or inspects the filesystem.
func (s *Shell) renderPile(pile *core.PilePreview) {
	header := widget.NewLabel(fmt.Sprintf("Pile preview — %d Entries", len(pile.Tiles)))
	header.TextStyle.Bold = true
	tiles := make([]fyne.CanvasObject, 0, len(pile.Tiles))
	for _, tile := range pile.Tiles {
		var content fyne.CanvasObject
		if len(tile.Image.Data) > 0 {
			image := canvas.NewImageFromResource(fyne.NewStaticResource(
				tile.Name+".jpg", append([]byte(nil), tile.Image.Data...),
			))
			image.FillMode = canvas.ImageFillContain
			image.SetMinSize(fyne.NewSize(72, 48))
			content = image
		} else {
			content = container.NewCenter(widget.NewIcon(pileGlyphResource(tile.Glyph)))
		}
		name := widget.NewLabel(tile.Name)
		name.Alignment = fyne.TextAlignCenter
		name.Truncation = fyne.TextTruncateEllipsis
		tiles = append(tiles, container.NewBorder(nil, name, nil, nil, content))
	}
	grid := container.NewGridWrap(fyne.NewSize(104, 96), tiles...)
	s.previewPile.Objects = []fyne.CanvasObject{header, container.NewVScroll(grid)}
	s.previewPile.Refresh()
}

func pileGlyphResource(glyph core.PileGlyph) fyne.Resource {
	switch glyph {
	case core.PilePhotoGlyph:
		return theme.FileImageIcon()
	case core.PileFolderGlyph:
		return theme.FolderIcon()
	default:
		return theme.FileIcon()
	}
}

func (s *Shell) clearPreview() {
	s.panel.Clear()
	s.previewImage.Resource = nil
	s.previewImage.Refresh()
	s.previewImage.Hide()
	s.previewPlaceholder.Show()
	s.previewPile.Hide()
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
