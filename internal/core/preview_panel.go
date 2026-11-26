package core

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// Preview panel defaults. The width is in logical pixels; the UI converts it
// to a Split offset using the current window width.
const (
	DefaultPreviewWidth float32 = 320
	MinPreviewWidth     float32 = 200
	MaxPreviewWidth     float32 = 640

	// maxPileDecodedPhotos bounds preview work for a large selection. Every
	// other Entry in the pile is represented by a glyph.
	maxPileDecodedPhotos = 3

	// DefaultPreviewWorkers bounds concurrent preview renders.
	DefaultPreviewWorkers = 4
)

// MultipleSelectedText is displayed in the preview panel for a Metadata Field
// whose value differs across the selected Entries. It is display-only: the
// detail list always shows each Entry's own value.
const MultipleSelectedText = "multiple selected"

// DefaultPreviewPhotoFields is the Metadata Field list shown for a Photo
// Folder until the user configures the preview panel.
var DefaultPreviewPhotoFields = []MetadataField{
	DateTakenField, CameraField, LensField, ExposureTimeField, ISOField,
	ApertureField, ResolutionField,
}

// DefaultPreviewRegularFields is the Metadata Field list shown for a Regular
// Folder until the user configures the preview panel.
var DefaultPreviewRegularFields = []MetadataField{
	SizeField, CreatedField, ModifiedField, OwnerField,
}

// PreviewField is one labelled value in the preview panel.
type PreviewField struct {
	Name MetadataField
	Text string
}

// PreviewView is the complete, immutable snapshot rendered by the preview
// panel. Metadata text comes from the selected Entries' already-merged
// Metadata, so the panel uses exactly the same source precedence as the detail
// view; differing values are aggregated into MultipleSelectedText here only.
type PreviewView struct {
	// Entry is set only for a single focused Entry. For a Pile preview it is
	// zero and Pile carries the selected Entries' visual parts.
	Entry       Entry
	Pile        *PilePreview
	PhotoFolder bool
	Mode        PreviewMode
	Fields      []PreviewField
	Image       PreviewImage
	Placeholder bool
	Status      string
}

// PreviewPanel owns the focused Entries, the panel's open state and width, and
// the two independent preview field lists. It talks only to the Previewer and
// Configuration ports, so core has no decoder libraries or filesystem calls.
// PreviewPool bounds concurrent preview renders. A pool can be shared by
// several panels; a single-panel app gets its own default pool.
type PreviewPool struct {
	workers chan struct{}
}

// NewPreviewPool creates a pool allowing at most workers renders at once.
func NewPreviewPool(workers int) *PreviewPool {
	if workers < 1 {
		workers = 1
	}
	return &PreviewPool{workers: make(chan struct{}, workers)}
}

func (p *PreviewPool) acquire(ctx context.Context) bool {
	select {
	case p.workers <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (p *PreviewPool) release() { <-p.workers }

type PreviewPanel struct {
	previewer Previewer
	config    Configuration
	pool      *PreviewPool

	mu      sync.RWMutex
	prefs   Preferences
	entries []Entry
	photo   bool
	view    PreviewView

	workMu     sync.Mutex
	workCancel context.CancelFunc
	workGen    uint64
}

// PanelOption configures a PreviewPanel.
type PanelOption func(*PreviewPanel)

// WithPreviewWorkers bounds the number of concurrent preview renders. Values
// below one are treated as one worker.
func WithPreviewWorkers(workers int) PanelOption {
	return func(p *PreviewPanel) { p.pool = NewPreviewPool(workers) }
}

// WithPreviewPool shares a bounded preview pool between panels.
func WithPreviewPool(pool *PreviewPool) PanelOption {
	return func(p *PreviewPanel) {
		if pool != nil {
			p.pool = pool
		}
	}
}

// NewPreviewPanel creates a preview panel. A nil Configuration keeps state in
// memory; a nil Previewer shows a placeholder with a status message. Preview
// work is bounded and cancellable by default.
func NewPreviewPanel(previewer Previewer, config Configuration, options ...PanelOption) *PreviewPanel {
	panel := &PreviewPanel{
		previewer: previewer,
		config:    config,
		pool:      NewPreviewPool(DefaultPreviewWorkers),
	}
	for _, option := range options {
		option(panel)
	}
	panel.prefs = previewDefaults(Preferences{})
	return panel
}

// Load restores persisted panel state through the Configuration port.
func (p *PreviewPanel) Load(ctx context.Context) error {
	if p.config == nil {
		return nil
	}
	prefs, err := p.config.Load(ctx)
	if err != nil {
		return fmt.Errorf("load preview preferences: %w", err)
	}
	p.mu.Lock()
	p.prefs = previewDefaults(prefs)
	p.mu.Unlock()
	return nil
}

// Save writes the panel's current state through the Configuration port. It is
// called when a window closes so a dragged width survives a restart.
func (p *PreviewPanel) Save(ctx context.Context) error {
	if p.config == nil {
		return nil
	}
	p.mu.RLock()
	current := clonePreferences(p.prefs)
	p.mu.RUnlock()
	if err := savePreferences(ctx, p.config, current, mergePreviewPreferences); err != nil {
		return fmt.Errorf("save preview preferences: %w", err)
	}
	return nil
}

// Preferences returns a copy of the preferences held by the panel.
func (p *PreviewPanel) Preferences() Preferences {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return clonePreferences(p.prefs)
}

// Open reports whether the panel is expanded.
func (p *PreviewPanel) Open() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.prefs.PreviewOpen == nil || *p.prefs.PreviewOpen
}

// SetOpen expands or collapses the panel and persists the choice.
func (p *PreviewPanel) SetOpen(ctx context.Context, open bool) error {
	return p.update(ctx, func(prefs *Preferences) { prefs.PreviewOpen = &open })
}

// Width returns the panel's persisted width in logical pixels.
func (p *PreviewPanel) Width() float32 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.prefs.PreviewWidth
}

// SetWidth stores and persists the panel width, clamped to a usable range.
func (p *PreviewPanel) SetWidth(ctx context.Context, width float32) error {
	if width < MinPreviewWidth {
		width = MinPreviewWidth
	}
	if width > MaxPreviewWidth {
		width = MaxPreviewWidth
	}
	return p.update(ctx, func(prefs *Preferences) { prefs.PreviewWidth = width })
}

// Fields returns a copy of the preview field list for a Folder profile.
func (p *PreviewPanel) Fields(photoFolder bool) []MetadataField {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return CloneFields(profileFields(p.prefs, photoFolder))
}

// SetFields replaces the preview field list for one Folder profile. Unknown
// fields and duplicates are ignored; the detail view profiles are untouched.
func (p *PreviewPanel) SetFields(ctx context.Context, photoFolder bool, fields []MetadataField) error {
	cleaned := ValidateFields(fields)
	return p.updateFields(ctx, photoFolder, func(current []MetadataField) []MetadataField {
		return cleaned
	})
}

// AddField appends a Metadata Field to one preview field list.
func (p *PreviewPanel) AddField(ctx context.Context, photoFolder bool, field MetadataField) error {
	if !IsKnownField(field) {
		return fmt.Errorf("unknown Metadata Field %q", field)
	}
	return p.updateFields(ctx, photoFolder, func(current []MetadataField) []MetadataField {
		for _, existing := range current {
			if existing == field {
				return current
			}
		}
		return append(current, field)
	})
}

// RemoveField removes a Metadata Field from one preview field list.
func (p *PreviewPanel) RemoveField(ctx context.Context, photoFolder bool, field MetadataField) error {
	return p.updateFields(ctx, photoFolder, func(current []MetadataField) []MetadataField {
		kept := make([]MetadataField, 0, len(current))
		for _, existing := range current {
			if existing != field {
				kept = append(kept, existing)
			}
		}
		return kept
	})
}

// MoveField moves a Metadata Field by delta positions in one preview field
// list. Out-of-range moves leave the list unchanged.
func (p *PreviewPanel) MoveField(ctx context.Context, photoFolder bool, field MetadataField, delta int) error {
	return p.updateFields(ctx, photoFolder, func(current []MetadataField) []MetadataField {
		index := FieldIndex(current, field)
		target := index + delta
		if index < 0 || target < 0 || target >= len(current) {
			return current
		}
		moved := CloneFields(current)
		moved[index], moved[target] = moved[target], moved[index]
		return moved
	})
}

// Focus renders the embedded preview and the configured field list for one
// Entry. PhotoFolder selects the profile and is derived by the caller from
// Folder classification.
func (p *PreviewPanel) Focus(ctx context.Context, entry Entry, photoFolder bool) PreviewView {
	return p.render(ctx, []Entry{entry}, photoFolder, PreviewEmbedded)
}

// FocusSelection renders a Pile preview for several selected Entries. Metadata
// Fields use the shared value when every Entry agrees and MultipleSelectedText
// when they do not. Entries are copied, so later changes to caller slices do
// not alter the panel's state.
func (p *PreviewPanel) FocusSelection(ctx context.Context, entries []Entry, photoFolder bool) PreviewView {
	return p.render(ctx, append([]Entry(nil), entries...), photoFolder, PreviewEmbedded)
}

// Develop re-renders one focused RAW Photo with the developer supplied to the
// Previewer. A Pile preview has no single RAW development target, so it is
// left unchanged. A failure keeps the embedded preview visible and reports a
// non-modal status message.
func (p *PreviewPanel) Develop(ctx context.Context) PreviewView {
	p.mu.RLock()
	entries, photoFolder := append([]Entry(nil), p.entries...), p.photo
	p.mu.RUnlock()
	if len(entries) != 1 {
		return p.View()
	}
	return p.render(ctx, entries, photoFolder, PreviewDeveloped)
}

// FocusAsync schedules one Entry's embedded preview on the bounded worker
// pool. done is called on the worker goroutine only if this render is still
// the newest one when it finishes; callers hand it to their UI toolkit.
func (p *PreviewPanel) FocusAsync(ctx context.Context, entry Entry, photoFolder bool, done func(PreviewView)) {
	p.schedule(ctx, []Entry{entry}, photoFolder, PreviewEmbedded, done)
}

// FocusSelectionAsync schedules a Pile preview. The Entries are copied before
// the worker starts, so later selection changes cannot alter this request.
func (p *PreviewPanel) FocusSelectionAsync(ctx context.Context, entries []Entry, photoFolder bool, done func(PreviewView)) {
	p.schedule(ctx, append([]Entry(nil), entries...), photoFolder, PreviewEmbedded, done)
}

// DevelopAsync schedules RAW development of the currently focused Entry.
func (p *PreviewPanel) DevelopAsync(ctx context.Context, done func(PreviewView)) {
	p.mu.RLock()
	entries, photoFolder := append([]Entry(nil), p.entries...), p.photo
	p.mu.RUnlock()
	if len(entries) != 1 {
		return
	}
	p.schedule(ctx, entries, photoFolder, PreviewDeveloped, done)
}

// CancelPreview cancels in-flight preview work. No result from a cancelled
// render is committed or delivered to its callback. Navigation calls this
// before scheduling a new render.
func (p *PreviewPanel) CancelPreview() {
	p.workMu.Lock()
	if p.workCancel != nil {
		p.workCancel()
		p.workCancel = nil
	}
	p.workGen++
	p.workMu.Unlock()
}

// Clear drops the focused Entries and the last rendered snapshot. It also
// cancels any scheduled render so a cleared preview cannot reappear.
func (p *PreviewPanel) Clear() {
	p.CancelPreview()
	p.mu.Lock()
	p.entries = nil
	p.view = PreviewView{}
	p.mu.Unlock()
}

// View returns the last rendered snapshot.
func (p *PreviewPanel) View() PreviewView {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return cloneView(p.view)
}

// schedule runs one render on the bounded pool. A newer request cancels the
// previous context; the generation guard prevents stale results from being
// committed or delivered even if a cancelled renderer ignores its context.
func (p *PreviewPanel) schedule(ctx context.Context, entries []Entry, photoFolder bool, mode PreviewMode, done func(PreviewView)) {
	workCtx, generation, cancel := p.beginWork(ctx)
	go func() {
		defer p.finishWork(generation, cancel)
		if !p.pool.acquire(workCtx) {
			return
		}
		defer p.pool.release()
		if !p.isCurrent(generation) || workCtx.Err() != nil {
			return
		}
		previous := p.View()
		view := p.buildView(workCtx, entries, photoFolder, mode, previous)
		if !p.isCurrent(generation) || workCtx.Err() != nil {
			return
		}
		p.commit(view, entries, photoFolder)
		if done != nil {
			done(cloneView(view))
		}
	}()
}

func (p *PreviewPanel) render(ctx context.Context, entries []Entry, photoFolder bool, mode PreviewMode) PreviewView {
	workCtx, generation, cancel := p.beginWork(ctx)
	defer p.finishWork(generation, cancel)
	previous := p.View()
	view := p.buildView(workCtx, entries, photoFolder, mode, previous)
	if workCtx.Err() == nil && p.isCurrent(generation) {
		p.commit(view, entries, photoFolder)
	}
	return cloneView(view)
}

func (p *PreviewPanel) beginWork(ctx context.Context) (context.Context, uint64, context.CancelFunc) {
	p.workMu.Lock()
	defer p.workMu.Unlock()
	if p.workCancel != nil {
		p.workCancel()
	}
	workCtx, cancel := context.WithCancel(ctx)
	p.workCancel = cancel
	p.workGen++
	return workCtx, p.workGen, cancel
}

func (p *PreviewPanel) isCurrent(generation uint64) bool {
	p.workMu.Lock()
	defer p.workMu.Unlock()
	return p.workGen == generation
}

func (p *PreviewPanel) finishWork(generation uint64, cancel context.CancelFunc) {
	p.workMu.Lock()
	if p.workGen == generation && p.workCancel != nil {
		p.workCancel = nil
	}
	p.workMu.Unlock()
	cancel()
}

func (p *PreviewPanel) commit(view PreviewView, entries []Entry, photoFolder bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = append([]Entry(nil), entries...)
	p.photo = photoFolder
	p.view = cloneView(view)
}

func (p *PreviewPanel) buildView(ctx context.Context, entries []Entry, photoFolder bool, mode PreviewMode, previous PreviewView) PreviewView {
	fields := p.Fields(photoFolder)
	view := PreviewView{
		PhotoFolder: photoFolder,
		Mode:        mode,
		Fields:      make([]PreviewField, 0, len(fields)),
	}
	if len(entries) == 1 {
		view.Entry = entries[0]
	}
	for _, field := range fields {
		view.Fields = append(view.Fields, PreviewField{
			Name: field, Text: aggregatedFieldText(entries, field),
		})
	}

	switch {
	case len(entries) > 1:
		view.Pile, view.Status = p.renderPile(ctx, entries)
	case len(entries) == 1:
		entry := entries[0]
		if p.previewer != nil {
			request := corePreviewRequest(entry, mode)
			image, err := p.previewer.Render(ctx, request)
			if err == nil {
				view.Image = image
				view.Mode = mode
			} else {
				// A failed development leaves the embedded preview in place; a
				// failed embedded render shows a placeholder instead.
				if mode == PreviewDeveloped && previous.Mode == PreviewEmbedded &&
					len(previous.Image.Data) > 0 && previous.Entry.Path == entry.Path {
					view.Image = previous.Image
					view.Mode = PreviewEmbedded
				}
				view.Status = fmt.Sprintf("preview %s: %v", entry.Name, err)
			}
		} else {
			view.Status = "preview adapter is not available"
		}
	default:
		view.Status = "no Entries selected"
	}
	view.Placeholder = view.Pile == nil && len(view.Image.Data) == 0
	if ctx.Err() != nil && view.Status == "" {
		view.Status = fmt.Sprintf("preview: %v", ctx.Err())
	}
	return view
}

// renderPile decodes at most three Photos through the Previewer in selection
// order. Every other Entry gets a glyph; failed Photo previews keep their
// Photo glyph and are reported as a non-modal status message.
func (p *PreviewPanel) renderPile(ctx context.Context, entries []Entry) (*PilePreview, string) {
	pile := &PilePreview{Tiles: make([]PileTile, 0, len(entries))}
	problems := make([]string, 0)
	decoded := 0
	reportedNoPreviewer := false
	for _, entry := range entries {
		glyph := glyphFor(entry)
		tile := PileTile{Name: entry.Name, Glyph: glyph}
		if glyph == PilePhotoGlyph && decoded < maxPileDecodedPhotos {
			if p.previewer == nil {
				if !reportedNoPreviewer {
					problems = append(problems, "preview adapter is not available")
					reportedNoPreviewer = true
				}
			} else {
				decoded++
				image, err := p.previewer.Render(ctx, corePreviewRequest(entry, PreviewEmbedded))
				if err != nil {
					problems = append(problems, fmt.Sprintf("preview %s: %v", entry.Name, err))
				} else {
					tile.Image = image
				}
			}
		}
		pile.Tiles = append(pile.Tiles, tile)
	}
	return pile, strings.Join(problems, "; ")
}

// aggregatedFieldText compares canonical values so that two Entries sharing a
// display string for different values are not silently merged. Blank is a
// shared value too; a mix of blank and non-blank values differs.
func aggregatedFieldText(entries []Entry, field MetadataField) string {
	if len(entries) == 0 {
		return ""
	}
	first := entries[0].Metadata.Value(field)
	for _, entry := range entries[1:] {
		if !reflect.DeepEqual(first, entry.Metadata.Value(field)) {
			return MultipleSelectedText
		}
	}
	if first == nil {
		return ""
	}
	return entries[0].Metadata.FieldText(field)
}

func corePreviewRequest(entry Entry, mode PreviewMode) PreviewRequest {
	return PreviewRequest{
		File: FileInfo{
			Name: entry.Name, Path: entry.Path, Size: entry.Size,
			Created: entry.Metadata.Created, Modified: entry.Metadata.Modified,
			Owner: entry.Metadata.Owner, Permissions: entry.Metadata.Permissions,
		},
		Mode: mode,
	}
}

func (p *PreviewPanel) update(ctx context.Context, mutate func(*Preferences)) error {
	p.mu.Lock()
	mutate(&p.prefs)
	prefs := clonePreferences(p.prefs)
	p.mu.Unlock()
	if p.config == nil {
		return nil
	}
	if err := savePreferences(ctx, p.config, prefs, mergePreviewPreferences); err != nil {
		return fmt.Errorf("save preview preferences: %w", err)
	}
	return nil
}

func (p *PreviewPanel) updateFields(ctx context.Context, photoFolder bool, mutate func([]MetadataField) []MetadataField) error {
	return p.update(ctx, func(prefs *Preferences) {
		if photoFolder {
			prefs.PreviewPhotoFields = mutate(CloneFields(prefs.PreviewPhotoFields))
		} else {
			prefs.PreviewRegularFields = mutate(CloneFields(prefs.PreviewRegularFields))
		}
	})
}

func previewDefaults(prefs Preferences) Preferences {
	prefs = clonePreferences(prefs)
	if prefs.PreviewOpen == nil {
		open := true
		prefs.PreviewOpen = &open
	}
	if prefs.PreviewWidth == 0 {
		prefs.PreviewWidth = DefaultPreviewWidth
	}
	if prefs.PreviewWidth < MinPreviewWidth {
		prefs.PreviewWidth = MinPreviewWidth
	}
	if prefs.PreviewWidth > MaxPreviewWidth {
		prefs.PreviewWidth = MaxPreviewWidth
	}
	if prefs.PreviewPhotoFields == nil {
		prefs.PreviewPhotoFields = CloneFields(DefaultPreviewPhotoFields)
	}
	if prefs.PreviewRegularFields == nil {
		prefs.PreviewRegularFields = CloneFields(DefaultPreviewRegularFields)
	}
	return prefs
}

func profileFields(prefs Preferences, photoFolder bool) []MetadataField {
	if photoFolder {
		return prefs.PreviewPhotoFields
	}
	return prefs.PreviewRegularFields
}

func cloneView(view PreviewView) PreviewView {
	view.Fields = append([]PreviewField(nil), view.Fields...)
	view.Image.Data = append([]byte(nil), view.Image.Data...)
	view.Pile = clonePile(view.Pile)
	return view
}
