package config_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/core"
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

func TestXDGStorePersistsDetailProfilesWidthsAndSort(t *testing.T) {
	xdgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgHome)
	t.Setenv("HOME", xdgHome)
	ctx := context.Background()
	store := config.NewXDG()

	prefs, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	if got, want := prefs.PhotoFolder.Fields, core.DefaultPhotoFolderFields; !reflect.DeepEqual(got, want) {
		t.Errorf("default Photo fields: got %v, want %v", got, want)
	}
	if got, want := prefs.RegularFolder.Fields, core.DefaultRegularFolderFields; !reflect.DeepEqual(got, want) {
		t.Errorf("default Regular fields: got %v, want %v", got, want)
	}

	prefs.PhotoFolder.Fields = []core.MetadataField{core.ISOField, core.NameField}
	prefs.PhotoFolder.Widths[core.ISOField] = 222
	prefs.Sort = core.SortState{Field: core.ISOField, Direction: core.SortDescending}
	if err := store.Save(ctx, prefs); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := config.NewXDG().Load(ctx)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if got, want := loaded.PhotoFolder.Fields, []core.MetadataField{core.ISOField, core.NameField}; !reflect.DeepEqual(got, want) {
		t.Errorf("Photo fields: got %v, want %v", got, want)
	}
	if got := loaded.PhotoFolder.Widths[core.ISOField]; got != 222 {
		t.Errorf("ISO width: got %d, want 222", got)
	}
	if got, want := loaded.Sort, (core.SortState{Field: core.ISOField, Direction: core.SortDescending}); got != want {
		t.Errorf("sort: got %+v, want %+v", got, want)
	}
}

func TestXDGStorePreservesExplicitlyHiddenFields(t *testing.T) {
	xdgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgHome)
	t.Setenv("HOME", xdgHome)
	ctx := context.Background()
	store := config.NewXDG()

	prefs, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	prefs.RegularFolder.Fields = []core.MetadataField{}
	if err := store.Save(ctx, prefs); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := config.NewXDG().Load(ctx)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if loaded.RegularFolder.Fields == nil || len(loaded.RegularFolder.Fields) != 0 {
		t.Fatalf("hidden fields: got %v, want an empty non-nil slice", loaded.RegularFolder.Fields)
	}
}
