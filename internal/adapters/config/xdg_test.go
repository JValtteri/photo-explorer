package config_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
)

func TestXDGStorePersistsStartFolderUnderXDGConfigHome(t *testing.T) {
	xdgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgHome)
	t.Setenv("HOME", xdgHome)

	store := config.NewXDG()
	prefs, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if prefs.StartFolder != xdgHome {
		t.Fatalf("default StartFolder: got %q, want %q", prefs.StartFolder, xdgHome)
	}

	prefs.StartFolder = "/photos"
	if err := store.Save(context.Background(), prefs); err != nil {
		t.Fatalf("Save: %v", err)
	}
	wantPath := filepath.Join(xdgHome, "photo-explorer", "preferences.json")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("preferences are not under XDG config home at %q: %v", wantPath, err)
	}

	loaded, err := config.NewXDG().Load(context.Background())
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if loaded.StartFolder != "/photos" {
		t.Errorf("loaded StartFolder: got %q, want %q", loaded.StartFolder, "/photos")
	}
}
