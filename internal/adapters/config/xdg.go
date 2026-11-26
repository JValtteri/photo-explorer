// Package config implements the core Configuration port with JSON files
// under the XDG config location. It is the only adapter that writes app state.
package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

const (
	appDir          = "photo-explorer"
	preferencesFile = "preferences.json"
)

// XDG is the local Configuration adapter.
type XDG struct{}

var _ core.Configuration = (*XDG)(nil)

// NewXDG creates an XDG-backed Configuration adapter.
func NewXDG() *XDG {
	return &XDG{}
}

// Path returns the JSON preferences file inside os.UserConfigDir().
func (x *XDG) Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find XDG config directory: %w", err)
	}
	return filepath.Join(base, appDir, preferencesFile), nil
}

// Load reads preferences, falling back to the user's home Folder when the
// file does not exist or a field is unset.
func (x *XDG) Load(ctx context.Context) (core.Preferences, error) {
	if err := ctx.Err(); err != nil {
		return core.Preferences{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return core.Preferences{}, fmt.Errorf("find home Folder: %w", err)
	}
	prefs := core.Preferences{StartFolder: home}
	path, err := x.Path()
	if err != nil {
		return prefs, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return prefs, nil
	}
	if err != nil {
		return prefs, fmt.Errorf("read preferences: %w", err)
	}
	var stored core.Preferences
	if err := json.Unmarshal(data, &stored); err != nil {
		return prefs, fmt.Errorf("parse preferences: %w", err)
	}
	if stored.StartFolder != "" {
		prefs.StartFolder = stored.StartFolder
	}
	// Preview state is optional in older files; nil fields mean defaults are
	// applied by core.PreviewPanel.Load.
	prefs.PreviewOpen = stored.PreviewOpen
	prefs.PreviewWidth = stored.PreviewWidth
	prefs.PreviewPhotoFields = stored.PreviewPhotoFields
	prefs.PreviewRegularFields = stored.PreviewRegularFields
	return prefs, nil
}

// Save writes preferences under the XDG config location.
func (x *XDG) Save(ctx context.Context, preferences core.Preferences) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := x.Path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(preferences, "", "  ")
	if err != nil {
		return fmt.Errorf("encode preferences: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write preferences: %w", err)
	}
	return nil
}
