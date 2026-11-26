package core

import (
	"context"
	"fmt"
	"sync"
)

// Preview panel defaults. The width is in logical pixels; the UI converts it
// to a Split offset using the current window width.
const (
	DefaultPreviewWidth float32 = 320
	MinPreviewWidth     float32 = 200
	MaxPreviewWidth     float32 = 640
)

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
// panel. Metadata text comes from the focused Entry's already-merged Metadata,
// so the panel uses exactly the same source precedence as the detail view.
type PreviewView struct {
	Entry       Entry
	PhotoFolder bool
	Mode        PreviewMode
	Fields      []PreviewField
	Image       PreviewImage
	Placeholder bool
	Status      string
}

// PreviewPanel owns the focused Photo, the panel's open state and width, and
// the two independent preview field lists. It talks only to the Previewer and
// Configuration ports, so core has no decoder libraries or filesystem calls.
type PreviewPanel struct {
	previewer Previewer
	config    Configuration

	mu    sync.RWMutex
	prefs Preferences
	entry Entry
	photo bool
	view  PreviewView
}

// NewPreviewPanel creates a preview panel. A nil Configuration keeps state in
// memory; a nil Previewer shows a placeholder with a status message.
func NewPreviewPanel(previewer Previewer, config Configuration) *PreviewPanel {
	panel := &PreviewPanel{previewer: previewer, config: config}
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
	if err := savePreviewPreferences(ctx, p.config, current); err != nil {
		return fmt.Errorf("save preview preferences: %w", err)
	}
	return nil
}

// savePreviewPreferences reloads the shared snapshot so a preview change never
// rolls back detail profiles, widths, sort or the start Folder saved by the
// Explorer since this panel was loaded.
func savePreviewPreferences(ctx context.Context, config Configuration, current Preferences) error {
	latest, err := config.Load(ctx)
	if err != nil {
		return fmt.Errorf("load preferences before save: %w", err)
	}
	if err := config.Save(ctx, previewPreferencesForSave(current, latest)); err != nil {
		return err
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
	return cloneFields(profileFields(p.prefs, photoFolder))
}

// SetFields replaces the preview field list for one Folder profile. Unknown
// fields and duplicates are ignored; the detail view profiles are untouched.
func (p *PreviewPanel) SetFields(ctx context.Context, photoFolder bool, fields []MetadataField) error {
	cleaned := cleanFields(fields)
	return p.updateFields(ctx, photoFolder, func(current []MetadataField) []MetadataField {
		return cleaned
	})
}

// AddField appends a Metadata Field to one preview field list.
func (p *PreviewPanel) AddField(ctx context.Context, photoFolder bool, field MetadataField) error {
	if !knownField(field) {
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
		index := indexOfField(current, field)
		target := index + delta
		if index < 0 || target < 0 || target >= len(current) {
			return current
		}
		moved := cloneFields(current)
		moved[index], moved[target] = moved[target], moved[index]
		return moved
	})
}

// Focus renders the embedded preview and the configured field list for one
// Entry. PhotoFolder selects the profile and is derived by the caller from
// Folder classification.
func (p *PreviewPanel) Focus(ctx context.Context, entry Entry, photoFolder bool) PreviewView {
	return p.render(ctx, entry, photoFolder, PreviewEmbedded)
}

// Develop re-renders the focused RAW Photo with the developer supplied to the
// Previewer. A failure keeps the embedded preview visible and reports a
// non-modal status message.
func (p *PreviewPanel) Develop(ctx context.Context) PreviewView {
	p.mu.RLock()
	entry, photoFolder := p.entry, p.photo
	p.mu.RUnlock()
	return p.render(ctx, entry, photoFolder, PreviewDeveloped)
}

// View returns the last rendered snapshot.
func (p *PreviewPanel) View() PreviewView {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return cloneView(p.view)
}

func (p *PreviewPanel) render(ctx context.Context, entry Entry, photoFolder bool, mode PreviewMode) PreviewView {
	p.mu.RLock()
	previous := cloneView(p.view)
	p.mu.RUnlock()
	fields := p.Fields(photoFolder)
	view := PreviewView{
		Entry:       entry,
		PhotoFolder: photoFolder,
		Mode:        mode,
		Fields:      make([]PreviewField, 0, len(fields)),
	}
	for _, field := range fields {
		view.Fields = append(view.Fields, PreviewField{Name: field, Text: entry.Metadata.FieldText(field)})
	}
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
	view.Placeholder = len(view.Image.Data) == 0
	if ctx.Err() != nil && view.Status == "" {
		view.Status = fmt.Sprintf("preview %s: %v", entry.Name, ctx.Err())
	}
	p.mu.Lock()
	p.entry, p.photo = entry, photoFolder
	p.view = cloneView(view)
	p.mu.Unlock()
	return view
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
	if err := savePreviewPreferences(ctx, p.config, prefs); err != nil {
		return fmt.Errorf("save preview preferences: %w", err)
	}
	return nil
}

func (p *PreviewPanel) updateFields(ctx context.Context, photoFolder bool, mutate func([]MetadataField) []MetadataField) error {
	return p.update(ctx, func(prefs *Preferences) {
		if photoFolder {
			prefs.PreviewPhotoFields = mutate(cloneFields(prefs.PreviewPhotoFields))
		} else {
			prefs.PreviewRegularFields = mutate(cloneFields(prefs.PreviewRegularFields))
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
		prefs.PreviewPhotoFields = cloneFields(DefaultPreviewPhotoFields)
	}
	if prefs.PreviewRegularFields == nil {
		prefs.PreviewRegularFields = cloneFields(DefaultPreviewRegularFields)
	}
	return prefs
}

func profileFields(prefs Preferences, photoFolder bool) []MetadataField {
	if photoFolder {
		return prefs.PreviewPhotoFields
	}
	return prefs.PreviewRegularFields
}

func cloneFields(fields []MetadataField) []MetadataField {
	if fields == nil {
		return nil
	}
	cloned := make([]MetadataField, len(fields))
	copy(cloned, fields)
	return cloned
}

func cleanFields(fields []MetadataField) []MetadataField {
	cleaned := make([]MetadataField, 0, len(fields))
	for _, field := range fields {
		if knownField(field) && indexOfField(cleaned, field) < 0 {
			cleaned = append(cleaned, field)
		}
	}
	return cleaned
}

func knownField(field MetadataField) bool {
	for _, candidate := range AllMetadataFields {
		if candidate == field {
			return true
		}
	}
	return false
}

func indexOfField(fields []MetadataField, field MetadataField) int {
	for i, candidate := range fields {
		if candidate == field {
			return i
		}
	}
	return -1
}

func cloneView(view PreviewView) PreviewView {
	view.Fields = append([]PreviewField(nil), view.Fields...)
	view.Image.Data = append([]byte(nil), view.Image.Data...)
	return view
}
