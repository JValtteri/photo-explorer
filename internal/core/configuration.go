package core

import "context"

// Configuration is the seam for persisted preferences. The local adapter
// stores them under the XDG config location; the UI edits them only through
// core commands.
type Configuration interface {
	Load(ctx context.Context) (Preferences, error)
	Save(ctx context.Context, preferences Preferences) error
}
