package gtkui

import (
	"context"
	"fmt"
	"sync"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview/raw"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// switchPreviewer lets one core.PreviewPanel live for the whole session
// while the GIO adapter is replaced on every mount switch. It only forwards
// Render to the preview adapter built for the current FileSystem.
type switchPreviewer struct {
	mu      sync.RWMutex
	current core.Previewer
}

func (s *switchPreviewer) set(fs core.FileSystem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Embedded previews by default; Develop RAW reaches LibRaw through the
	// developer, exactly as cmd/photo-explorer wires it.
	s.current = preview.New(fs, preview.WithDeveloper(raw.New(fs)))
}

func (s *switchPreviewer) Render(ctx context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	s.mu.RLock()
	current := s.current
	s.mu.RUnlock()
	if current == nil {
		return core.PreviewImage{}, fmt.Errorf("no preview adapter for %q", request.File.Path)
	}
	return current.Render(ctx, request)
}

// shownPreview is a core.PreviewView with its images already decoded into
// textures, so the main loop only swaps paintables.
type shownPreview struct {
	view  core.PreviewView
	image *gdk.Texture   // single Photo, or nil
	tiles []*gdk.Texture // per Pile tile, nil where core gave a glyph
}

// preview is the right-hand panel. Core's PreviewPanel owns focus, workers,
// cancellation, stale-result dropping, field lists and open/width state.
type previewUI struct {
	panel     *core.PreviewPanel
	previewer *switchPreviewer

	paned   *gtk.Paned // detail | preview
	box     *gtk.Box
	toggle  *gtk.ToggleButton
	develop *gtk.Button
	stack   *gtk.Stack // "image", "pile" or "placeholder"
	picture *gtk.Picture
	pileHdr *gtk.Label
	pile    *gtk.FlowBox
	fields  *gtk.Grid
	status  *gtk.Label

	pending    bool // waiting for an allocation to apply the stored width
	widthTimer glib.SourceHandle
	shown      shownPreview
	shows      int // applied results, for the smoke test
}

func (a *app) newPreviewPanel() {
	a.pv.previewer = &switchPreviewer{}
	a.pv.panel = core.NewPreviewPanel(a.pv.previewer, a.config)
	if err := a.pv.panel.Load(a.ctx); err != nil {
		a.setStatus(err.Error())
	}
}

// buildPreview wraps the detail view in a Paned with the preview panel as
// its end child. The panel keeps its width when the window resizes.
func (a *app) buildPreview(detail gtk.Widgetter) gtk.Widgetter {
	pv := &a.pv
	title := gtk.NewLabel("Preview")
	title.AddCSSClass("heading")
	title.SetXAlign(0)
	title.SetHExpand(true)
	pv.develop = gtk.NewButtonWithLabel("Develop RAW")
	pv.develop.SetTooltipText("Render the RAW data with LibRaw instead of the embedded preview")
	pv.develop.SetSensitive(false)
	pv.develop.ConnectClicked(a.developPreview)
	header := gtk.NewBox(gtk.OrientationHorizontal, 6)
	header.Append(title)
	header.Append(pv.develop)

	pv.picture = gtk.NewPicture()
	pv.picture.SetContentFit(gtk.ContentFitContain)
	pv.picture.SetCanShrink(true)
	placeholder := gtk.NewLabel("No preview available")
	placeholder.AddCSSClass("dim-label")

	pv.pileHdr = gtk.NewLabel("")
	pv.pileHdr.SetXAlign(0)
	pv.pileHdr.AddCSSClass("heading")
	pv.pile = gtk.NewFlowBox()
	pv.pile.SetSelectionMode(gtk.SelectionNone)
	pv.pile.SetHomogeneous(true)
	pv.pile.SetMaxChildrenPerLine(8)
	pv.pile.SetVAlign(gtk.AlignStart)
	pileScroll := gtk.NewScrolledWindow()
	pileScroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	pileScroll.SetChild(pv.pile)
	pileScroll.SetVExpand(true)
	pileBox := gtk.NewBox(gtk.OrientationVertical, 4)
	pileBox.Append(pv.pileHdr)
	pileBox.Append(pileScroll)

	pv.stack = gtk.NewStack()
	pv.stack.SetVExpand(true)
	pv.stack.AddNamed(pv.picture, "image")
	pv.stack.AddNamed(pileBox, "pile")
	pv.stack.AddNamed(placeholder, "placeholder")
	pv.stack.SetVisibleChildName("placeholder")

	pv.fields = gtk.NewGrid()
	pv.fields.SetColumnSpacing(12)
	pv.fields.SetRowSpacing(2)
	fieldScroll := gtk.NewScrolledWindow()
	fieldScroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	fieldScroll.SetPropagateNaturalHeight(true)
	fieldScroll.SetMaxContentHeight(260)
	fieldScroll.SetChild(pv.fields)

	pv.status = gtk.NewLabel("")
	pv.status.SetXAlign(0)
	pv.status.SetWrap(true)
	pv.status.AddCSSClass("dim-label")

	pv.box = gtk.NewBox(gtk.OrientationVertical, 6)
	pv.box.SetMarginTop(6)
	pv.box.SetMarginBottom(6)
	pv.box.SetMarginStart(6)
	pv.box.SetMarginEnd(6)
	pv.box.SetSizeRequest(int(core.MinPreviewWidth), -1)
	pv.box.SetFocusable(true) // a Tab stop even when nothing in it is (focus.go)
	pv.box.Append(header)
	pv.box.Append(pv.stack)
	pv.box.Append(gtk.NewSeparator(gtk.OrientationHorizontal))
	pv.box.Append(fieldScroll)
	pv.box.Append(pv.status)

	pv.paned = gtk.NewPaned(gtk.OrientationHorizontal)
	pv.paned.SetStartChild(detail)
	pv.paned.SetEndChild(pv.box)
	pv.paned.SetResizeEndChild(false)
	pv.paned.SetShrinkEndChild(false)
	pv.paned.NotifyProperty("position", a.previewMoved)
	pv.box.SetVisible(pv.panel.Open())
	if pv.panel.Open() {
		a.applyPreviewWidth()
	}
	a.renderFields(nil)
	return pv.paned
}

func (a *app) buildPreviewToggle() gtk.Widgetter {
	t := gtk.NewToggleButton()
	t.SetIconName("image-x-generic-symbolic")
	t.SetTooltipText("Preview panel (F11)")
	t.AddCSSClass("flat")
	t.SetActive(a.pv.panel.Open())
	t.ConnectToggled(func() { a.setPreviewOpen(t.Active()) })
	a.pv.toggle = t
	return t
}

// applyPreviewWidth sets the divider from core's stored width once the
// Paned has a size. Width is measured as Paned width minus position, the
// same way previewMoved stores it, so it does not drift by the handle.
func (a *app) applyPreviewWidth() {
	pv := &a.pv
	pv.pending = true
	pv.paned.AddTickCallback(func(gtk.Widgetter, gdk.FrameClocker) bool {
		w := pv.paned.Width()
		if w <= 0 {
			return true
		}
		pv.paned.SetPosition(w - int(pv.panel.Width()))
		pv.pending = false
		return false
	})
}

// previewMoved saves a dragged width half a second after the last move.
// A window resize moves the divider too but keeps the width, so nothing is
// written then.
func (a *app) previewMoved() {
	pv := &a.pv
	if pv.pending || !pv.box.Visible() {
		return
	}
	if pv.widthTimer != 0 {
		glib.SourceRemove(pv.widthTimer)
	}
	pv.widthTimer = glib.TimeoutAdd(widthSaveDelay, func() bool {
		pv.widthTimer = 0
		if pv.pending || !pv.box.Visible() {
			return false
		}
		w := float32(pv.paned.Width() - pv.paned.Position())
		if w > 0 && w != pv.panel.Width() {
			if err := pv.panel.SetWidth(a.ctx, w); err != nil {
				a.setStatus("save preview width: " + err.Error())
			}
		}
		return false
	})
}

// setPreviewOpen collapses or restores the panel (toolbar button, F11) and
// persists the state through core. A collapsed panel does no preview work.
func (a *app) setPreviewOpen(open bool) {
	pv := &a.pv
	if open != pv.panel.Open() {
		if err := pv.panel.SetOpen(a.ctx, open); err != nil {
			a.setStatus("save preview state: " + err.Error())
		}
	}
	if pv.toggle.Active() != open {
		pv.toggle.SetActive(open)
	}
	if open == pv.box.Visible() {
		return
	}
	pv.box.SetVisible(open)
	if open {
		a.applyPreviewWidth()
		a.focusPreview()
	} else {
		a.clearPreview()
	}
}

// photoFolderFor picks the preview profile from core's classification: a
// Folder carries its own flag, a File uses the current Folder's.
func (a *app) photoFolderFor(e core.Entry) bool {
	if e.Kind == core.FolderKind {
		return e.IsPhotoFolder
	}
	return a.explorer.IsPhotoFolder()
}

// focusPreview schedules the selection's preview on core's worker pool.
// Core cancels the previous render and never delivers a stale one.
func (a *app) focusPreview() {
	pv := &a.pv
	if !pv.box.Visible() {
		return
	}
	var entries []core.Entry
	for _, p := range a.selectedPaths() {
		if e, ok := a.byPath[p]; ok {
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		a.clearPreview()
		return
	}
	photo := a.photoFolderFor(entries[0])
	if len(entries) == 1 {
		pv.panel.FocusAsync(a.ctx, entries[0], photo, a.previewDone())
	} else {
		pv.panel.FocusSelectionAsync(a.ctx, entries, photo, a.previewDone())
	}
}

func (a *app) developPreview() {
	a.pv.status.SetText("Developing RAW…")
	a.pv.develop.SetSensitive(false)
	a.pv.panel.DevelopAsync(a.ctx, a.previewDone())
}

// previewDone runs on core's worker goroutine. It decodes the JPEGs into
// textures there (GdkTexture loading is thread-safe), then hands the result
// to the main loop.
func (a *app) previewDone() func(core.PreviewView) {
	return func(view core.PreviewView) {
		shown := shownPreview{view: view, image: texture(view.Image)}
		if view.Pile != nil {
			for _, t := range view.Pile.Tiles {
				shown.tiles = append(shown.tiles, texture(t.Image))
			}
		}
		glib.IdleAdd(func() { a.showPreview(shown) })
	}
}

func texture(img core.PreviewImage) *gdk.Texture {
	if len(img.Data) == 0 {
		return nil
	}
	t, err := gdk.NewTextureFromBytes(glib.NewBytes(img.Data))
	if err != nil {
		return nil
	}
	return t
}

// showPreview applies a finished render. A Clear or a newer focus between
// the render and this idle callback makes it stale: core's View no longer
// matches, so it is dropped.
func (a *app) showPreview(s shownPreview) {
	pv := &a.pv
	current := pv.panel.View()
	if !pv.box.Visible() || !sameView(current, s.view) {
		return
	}
	pv.shown = s
	view := s.view
	switch {
	case view.Pile != nil:
		a.renderPile(s)
		pv.stack.SetVisibleChildName("pile")
	case s.image != nil:
		pv.picture.SetPaintable(s.image)
		pv.stack.SetVisibleChildName("image")
	default:
		pv.picture.SetPaintable(nil)
		pv.stack.SetVisibleChildName("placeholder")
	}
	a.renderFields(view.Fields)
	pv.status.SetText(view.Status)
	pv.develop.SetSensitive(view.Pile == nil && core.IsRawName(view.Entry.Name) && view.Mode != core.PreviewDeveloped)
	// The preview's own problems ("unsupported Photo preview") stay in the
	// panel's status line, as in the Fyne UI; the window status bar keeps
	// the last operation's result instead of having it overwritten.
	pv.shows++
}

// sameView reports whether a delivered render is still core's current one.
func sameView(current, got core.PreviewView) bool {
	if current.Entry.Path != got.Entry.Path || current.Mode != got.Mode || (current.Pile == nil) != (got.Pile == nil) {
		return false
	}
	if current.Pile == nil {
		return true
	}
	if len(current.Pile.Tiles) != len(got.Pile.Tiles) {
		return false
	}
	for i := range current.Pile.Tiles {
		if current.Pile.Tiles[i].Name != got.Pile.Tiles[i].Name {
			return false
		}
	}
	return true
}

func (a *app) renderPile(s shownPreview) {
	pv := &a.pv
	pv.pileHdr.SetText(fmt.Sprintf("Pile preview — %d Entries", len(s.view.Pile.Tiles)))
	pv.pile.RemoveAll()
	for i, tile := range s.view.Pile.Tiles {
		var content gtk.Widgetter
		if tex := s.tiles[i]; tex != nil {
			pic := gtk.NewPictureForPaintable(tex)
			pic.SetContentFit(gtk.ContentFitContain)
			pic.SetCanShrink(true)
			pic.SetSizeRequest(96, 72)
			content = pic
		} else {
			img := gtk.NewImageFromIconName(pileGlyphIcon(tile.Glyph))
			img.SetPixelSize(48)
			img.SetSizeRequest(96, 72)
			content = img
		}
		name := gtk.NewLabel(tile.Name)
		name.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		name.SetMaxWidthChars(12)
		box := gtk.NewBox(gtk.OrientationVertical, 2)
		box.SetTooltipText(tile.Name)
		box.Append(content)
		box.Append(name)
		pv.pile.Insert(box, -1)
	}
}

func pileGlyphIcon(glyph core.PileGlyph) string {
	switch glyph {
	case core.PilePhotoGlyph:
		return "image-x-generic"
	case core.PileFolderGlyph:
		return "folder"
	default:
		return "text-x-generic"
	}
}

// renderFields lists the preview profile's fields. Core has already put
// "multiple selected" where the selected Entries differ.
func (a *app) renderFields(fields []core.PreviewField) {
	grid := a.pv.fields
	for child := grid.FirstChild(); child != nil; child = grid.FirstChild() {
		grid.Remove(child)
	}
	for i, f := range fields {
		name := gtk.NewLabel(string(f.Name))
		name.SetXAlign(0)
		name.SetYAlign(0)
		name.AddCSSClass("dim-label")
		value := gtk.NewLabel(f.Text)
		value.SetXAlign(0)
		value.SetWrap(true)
		value.SetSelectable(true)
		value.SetHExpand(true)
		if f.Text == core.MultipleSelectedText {
			value.AddCSSClass("dim-label")
		}
		grid.Attach(name, 0, i, 1, 1)
		grid.Attach(value, 1, i, 1, 1)
	}
}

// clearPreview drops the focus in core (cancelling any render) and empties
// the panel.
func (a *app) clearPreview() {
	pv := &a.pv
	pv.panel.Clear()
	pv.shown = shownPreview{}
	pv.picture.SetPaintable(nil)
	pv.pile.RemoveAll()
	pv.stack.SetVisibleChildName("placeholder")
	a.renderFields(nil)
	pv.status.SetText("")
	pv.develop.SetSensitive(false)
}
