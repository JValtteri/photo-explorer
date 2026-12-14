package core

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

	// SkipChildFolderSizes turns off measuring the shown Folder's child
	// Folders, which reads their whole subtrees. Measuring is on by default,
	// so a file without the field keeps it on.
	SkipChildFolderSizes bool `json:",omitempty"`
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
	if prefs.Sort.Direction <= SortDescending && prefs.Sort.Direction != SortDefault && IsKnownField(prefs.Sort.Field) {
		normalized.Sort = prefs.Sort
	}
	normalized.SkipChildFolderSizes = prefs.SkipChildFolderSizes
	normalized.PreviewOpen = cloneBoolPtr(prefs.PreviewOpen)
	normalized.PreviewWidth = prefs.PreviewWidth
	normalized.PreviewPhotoFields = CloneFields(prefs.PreviewPhotoFields)
	normalized.PreviewRegularFields = CloneFields(prefs.PreviewRegularFields)
	return normalized
}

func clonePreferences(prefs Preferences) Preferences {
	clone := prefs
	clone.PhotoFolder = cloneDetailProfile(prefs.PhotoFolder)
	clone.RegularFolder = cloneDetailProfile(prefs.RegularFolder)
	clone.PreviewOpen = cloneBoolPtr(prefs.PreviewOpen)
	clone.PreviewPhotoFields = CloneFields(prefs.PreviewPhotoFields)
	clone.PreviewRegularFields = CloneFields(prefs.PreviewRegularFields)
	return clone
}

func cloneBoolPtr(value *bool) *bool {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
