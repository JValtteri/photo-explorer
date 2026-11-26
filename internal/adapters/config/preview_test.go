package config_test

import (
	"context"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestXDGStorePersistsPreviewPanelStateAndFieldLists(t *testing.T) {
	xdgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgHome)
	t.Setenv("HOME", xdgHome)
	ctx := context.Background()
	store := config.NewXDG()

	prefs, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if prefs.PreviewOpen != nil {
		t.Errorf("fresh install chose a preview state: %v", *prefs.PreviewOpen)
	}

	closed := false
	prefs.PreviewOpen = &closed
	prefs.PreviewWidth = 420
	prefs.PreviewPhotoFields = []core.MetadataField{core.ISOField, core.CameraField}
	prefs.PreviewRegularFields = []core.MetadataField{}
	if err := store.Save(ctx, prefs); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := config.NewXDG().Load(ctx)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if loaded.PreviewOpen == nil || *loaded.PreviewOpen {
		t.Errorf("collapsed state was not persisted: %+v", loaded.PreviewOpen)
	}
	if loaded.PreviewWidth != 420 {
		t.Errorf("width: got %v, want 420", loaded.PreviewWidth)
	}
	wantPhoto := []core.MetadataField{core.ISOField, core.CameraField}
	if len(loaded.PreviewPhotoFields) != len(wantPhoto) {
		t.Fatalf("Photo preview fields: got %q, want %q", loaded.PreviewPhotoFields, wantPhoto)
	}
	for i, field := range wantPhoto {
		if loaded.PreviewPhotoFields[i] != field {
			t.Errorf("Photo preview field %d: got %q, want %q", i, loaded.PreviewPhotoFields[i], field)
		}
	}
	if loaded.PreviewRegularFields == nil || len(loaded.PreviewRegularFields) != 0 {
		t.Errorf("explicitly emptied Regular fields were restored to defaults: %q", loaded.PreviewRegularFields)
	}
}
