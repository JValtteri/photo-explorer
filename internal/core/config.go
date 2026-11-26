package core

import "context"

// Configuration is the seam for persisted preferences. The local adapter
// stores them under the XDG config location; the UI edits them only through
// core commands.
type Configuration interface {
	Load(ctx context.Context) (Preferences, error)
	Save(ctx context.Context, preferences Preferences) error
}

// SortDirection is the direction of a single-field detail sort. SortDefault
// restores the familiar folders-first, case-insensitive Name order.
type SortDirection uint8

const (
	SortDefault SortDirection = iota
	SortAscending
	SortDescending
)

// SortState is the current detail-view sort. Field is ignored when Direction
// is SortDefault.
type SortState struct {
	Field     MetadataField
	Direction SortDirection
}

// FolderProfile identifies one of the two configured detail field profiles.
// The current Folder's classification selects which one is applied.
type FolderProfile string

const (
	RegularFolderProfile FolderProfile = "Regular Folder"
	PhotoFolderProfile   FolderProfile = "Photo Folder"
)

const (
	// DefaultFieldWidth is the starting width of a Metadata Field column in
	// device-independent pixels.
	DefaultFieldWidth = 140
	// DefaultNameFieldWidth gives Names room for long file names.
	DefaultNameFieldWidth = 240
	// MinFieldWidth prevents a persisted width from making a column unusable.
	MinFieldWidth = 48
)

// DetailProfile is the field selection, ordering and width configuration for
// one Folder classification. Widths are keyed by Metadata Field, so they
// survive reordering.
type DetailProfile struct {
	Fields []MetadataField
	Widths map[MetadataField]int
}

// DefaultRegularFolderFields are shown in a Regular Folder on first launch.
var DefaultRegularFolderFields = []MetadataField{
	NameField, TypeField, SizeField, ModifiedField, OwnerField,
}

// DefaultPhotoFolderFields are shown in a Photo Folder on first launch.
var DefaultPhotoFolderFields = []MetadataField{
	NameField, TypeField, SizeField, DateTakenField, CameraField,
	ExposureTimeField, ISOField, ApertureField, ResolutionField,
}

// Preferences is the persisted application state currently in use. The
// Explorer owns the detail profiles, widths, sort and start Folder; the
// PreviewPanel owns the preview panel state and its own field lists.
type Preferences struct {
	StartFolder string

	PhotoFolder   DetailProfile
	RegularFolder DetailProfile
	Sort          SortState

	// PreviewOpen is nil until the user has chosen a panel state, so the panel
	// starts open on a fresh install and a saved false survives a restart.
	PreviewOpen *bool `json:",omitempty"`
	// PreviewWidth is the panel width in logical pixels; zero means default.
	PreviewWidth float32 `json:",omitempty"`

	// PreviewPhotoFields and PreviewRegularFields are the preview panel's own
	// ordered field lists. nil means the profile's default list; an explicitly
	// emptied list is stored as [] and stays empty.
	PreviewPhotoFields   []MetadataField `json:"PreviewPhotoFields"`
	PreviewRegularFields []MetadataField `json:"PreviewRegularFields"`
}

// DefaultPreferences returns the preferences used when no saved state exists.
func DefaultPreferences(startFolder string) Preferences {
	return Preferences{
		StartFolder:   startFolder,
		PhotoFolder:   newDetailProfile(DefaultPhotoFolderFields),
		RegularFolder: newDetailProfile(DefaultRegularFolderFields),
		Sort:          SortState{Field: NameField, Direction: SortDefault},
	}
}

// NormalizePreferences fills unset values from defaults. An explicitly empty
// Fields slice is preserved: a user may hide every Metadata Field through
// Preferences. Preview state is copied verbatim so the PreviewPanel can apply
// its own defaults without a saved choice being mistaken for an unset one.
func NormalizePreferences(prefs, defaults Preferences) Preferences {
	normalized := defaults
	if prefs.StartFolder != "" {
		normalized.StartFolder = prefs.StartFolder
	}
	normalized.PhotoFolder = normalizeDetailProfile(prefs.PhotoFolder, defaults.PhotoFolder)
	normalized.RegularFolder = normalizeDetailProfile(prefs.RegularFolder, defaults.RegularFolder)
	if prefs.Sort.Direction <= SortDescending && prefs.Sort.Direction != SortDefault && validField(prefs.Sort.Field) {
		normalized.Sort = prefs.Sort
	}
	normalized.PreviewOpen = cloneBoolPtr(prefs.PreviewOpen)
	normalized.PreviewWidth = prefs.PreviewWidth
	normalized.PreviewPhotoFields = cloneFields(prefs.PreviewPhotoFields)
	normalized.PreviewRegularFields = cloneFields(prefs.PreviewRegularFields)
	return normalized
}

func newDetailProfile(fields []MetadataField) DetailProfile {
	profile := DetailProfile{
		Fields: append([]MetadataField(nil), fields...),
		Widths: make(map[MetadataField]int, len(AllMetadataFields)),
	}
	for _, field := range AllMetadataFields {
		profile.Widths[field] = defaultWidth(field)
	}
	return profile
}

func normalizeDetailProfile(profile, defaults DetailProfile) DetailProfile {
	normalized := newDetailProfile(defaults.Fields)
	if profile.Fields != nil {
		normalized.Fields = validFields(profile.Fields)
	}
	for _, field := range AllMetadataFields {
		if width := profile.Widths[field]; width >= MinFieldWidth {
			normalized.Widths[field] = width
		}
	}
	return normalized
}

func defaultWidth(field MetadataField) int {
	if field == NameField {
		return DefaultNameFieldWidth
	}
	return DefaultFieldWidth
}

func validFields(fields []MetadataField) []MetadataField {
	result := make([]MetadataField, 0, len(fields))
	seen := make(map[MetadataField]bool, len(fields))
	for _, field := range fields {
		if !validField(field) || seen[field] {
			continue
		}
		seen[field] = true
		result = append(result, field)
	}
	return result
}

func validField(field MetadataField) bool {
	for _, known := range AllMetadataFields {
		if field == known {
			return true
		}
	}
	return false
}

func clonePreferences(prefs Preferences) Preferences {
	clone := prefs
	clone.PhotoFolder = cloneDetailProfile(prefs.PhotoFolder)
	clone.RegularFolder = cloneDetailProfile(prefs.RegularFolder)
	clone.PreviewOpen = cloneBoolPtr(prefs.PreviewOpen)
	clone.PreviewPhotoFields = cloneFields(prefs.PreviewPhotoFields)
	clone.PreviewRegularFields = cloneFields(prefs.PreviewRegularFields)
	return clone
}

// explorerPreferencesForSave carries Explorer-owned fields into the latest
// stored snapshot. The PreviewPanel owns the preview fields in that snapshot,
// so saving one side must not restore a stale copy of the other.
func explorerPreferencesForSave(current, latest Preferences) Preferences {
	latest.StartFolder = current.StartFolder
	latest.PhotoFolder = cloneDetailProfile(current.PhotoFolder)
	latest.RegularFolder = cloneDetailProfile(current.RegularFolder)
	latest.Sort = current.Sort
	return latest
}

// previewPreferencesForSave carries PreviewPanel-owned fields into the latest
// stored snapshot while keeping the detail profiles, widths, sort and start
// Folder that the Explorer last saved.
func previewPreferencesForSave(current, latest Preferences) Preferences {
	latest.PreviewOpen = cloneBoolPtr(current.PreviewOpen)
	latest.PreviewWidth = current.PreviewWidth
	latest.PreviewPhotoFields = cloneFields(current.PreviewPhotoFields)
	latest.PreviewRegularFields = cloneFields(current.PreviewRegularFields)
	return latest
}

func cloneBoolPtr(value *bool) *bool {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneDetailProfile(profile DetailProfile) DetailProfile {
	clone := DetailProfile{Fields: cloneFields(profile.Fields)}
	if profile.Widths != nil {
		clone.Widths = make(map[MetadataField]int, len(profile.Widths))
		for field, width := range profile.Widths {
			clone.Widths[field] = width
		}
	}
	return clone
}
