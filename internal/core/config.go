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
}
