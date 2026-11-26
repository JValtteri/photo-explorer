package core

import "context"

// Configuration is the seam for persisted preferences. The local adapter
// stores them under the XDG config location; no preference UI exists yet.
type Configuration interface {
	Load(ctx context.Context) (Preferences, error)
	Save(ctx context.Context, preferences Preferences) error
}

// Preferences is the persisted application state currently in use.
type Preferences struct {
	StartFolder string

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
