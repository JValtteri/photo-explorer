package core

// FolderProfile identifies one of the two configured detail field profiles.
// The current Folder's classification selects which one is applied.
type FolderProfile string

const (
	RegularFolderProfile FolderProfile = "Regular Folder"
	PhotoFolderProfile   FolderProfile = "Photo Folder"
)

const (
	// DefaultFieldWidth is the starting width of a Metadata Field in the
	// detail view, in device-independent pixels.
	DefaultFieldWidth = 140
	// DefaultNameFieldWidth gives Names room for long file names.
	DefaultNameFieldWidth = 240
	// MinFieldWidth prevents a persisted width from making a Field unusable.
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
		normalized.Fields = ValidateFields(profile.Fields)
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

func cloneDetailProfile(profile DetailProfile) DetailProfile {
	clone := DetailProfile{Fields: CloneFields(profile.Fields)}
	if profile.Widths != nil {
		clone.Widths = make(map[MetadataField]int, len(profile.Widths))
		for field, width := range profile.Widths {
			clone.Widths[field] = width
		}
	}
	return clone
}
