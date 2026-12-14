package core_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestExplorerProfileFollowsFolderClassificationAndControlsVisibility(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/regular": {{Name: "notes.txt", Path: "/regular/notes.txt"}},
		"/photos":  {{Name: "holiday.jpg", Path: "/photos/holiday.jpg"}},
	}}
	reader := metadataReaderFunc(func(context.Context, core.FileInfo) (core.Metadata, error) {
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	})
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorer(context.Background(), files, core.WithConfiguration(config), core.WithMetadataReader(reader))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	ctx := context.Background()

	if _, err := explorer.Open(ctx, "/regular"); err != nil {
		t.Fatalf("Open regular Folder: %v", err)
	}
	waitMetadata(t, explorer)
	if got := explorer.CurrentProfile(); got != core.RegularFolderProfile {
		t.Errorf("regular Folder profile: got %q, want %q", got, core.RegularFolderProfile)
	}
	if got, want := explorer.VisibleFields(), core.DefaultRegularFolderFields; !reflect.DeepEqual(got, want) {
		t.Errorf("regular fields: got %v, want %v", got, want)
	}

	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open Photo Folder: %v", err)
	}
	waitMetadata(t, explorer)
	if got := explorer.CurrentProfile(); got != core.PhotoFolderProfile {
		t.Errorf("Photo Folder profile: got %q, want %q", got, core.PhotoFolderProfile)
	}
	if got, want := explorer.VisibleFields(), core.DefaultPhotoFolderFields; !reflect.DeepEqual(got, want) {
		t.Errorf("photo fields: got %v, want %v", got, want)
	}

	if err := explorer.SetProfileFields(ctx, core.PhotoFolderProfile, []core.MetadataField{core.NameField, core.ISOField}); err != nil {
		t.Fatalf("SetProfileFields: %v", err)
	}
	if got, want := explorer.VisibleFields(), []core.MetadataField{core.NameField, core.ISOField}; !reflect.DeepEqual(got, want) {
		t.Errorf("photo fields after preference change: got %v, want %v", got, want)
	}
	if err := explorer.SetProfileFields(ctx, core.RegularFolderProfile, []core.MetadataField{core.NameField, core.OwnerField}); err != nil {
		t.Fatalf("SetProfileFields: %v", err)
	}
	if _, err := explorer.Open(ctx, "/regular"); err != nil {
		t.Fatalf("reopen regular Folder: %v", err)
	}
	waitMetadata(t, explorer)
	if got, want := explorer.VisibleFields(), []core.MetadataField{core.NameField, core.OwnerField}; !reflect.DeepEqual(got, want) {
		t.Errorf("regular fields after preference change: got %v, want %v", got, want)
	}
}

func TestExplorerPersistsProfileOrderAndFieldWidths(t *testing.T) {
	files := &testFS{flat: []core.FileInfo{{Name: "holiday.jpg", Path: "/p/holiday.jpg"}}}
	reader := metadataReaderFunc(func(context.Context, core.FileInfo) (core.Metadata, error) {
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	})
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorer(context.Background(), files, core.WithConfiguration(config), core.WithMetadataReader(reader))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)

	fields := []core.MetadataField{core.ISOField, core.NameField, core.ApertureField}
	if err := explorer.SetProfileFields(ctx, core.PhotoFolderProfile, fields); err != nil {
		t.Fatalf("SetProfileFields: %v", err)
	}
	if err := explorer.MoveProfileField(ctx, core.PhotoFolderProfile, core.ISOField, 1); err != nil {
		t.Fatalf("MoveProfileField: %v", err)
	}
	if err := explorer.SetFieldWidth(ctx, core.PhotoFolderProfile, core.ISOField, 222); err != nil {
		t.Fatalf("SetFieldWidth: %v", err)
	}
	wantFields := []core.MetadataField{core.NameField, core.ISOField, core.ApertureField}
	if got := explorer.VisibleFields(); !reflect.DeepEqual(got, wantFields) {
		t.Errorf("visible fields: got %v, want %v", got, wantFields)
	}
	if got := explorer.FieldWidth(core.ISOField); got != 222 {
		t.Errorf("ISO width: got %d, want 222", got)
	}
	if got := config.prefs.PhotoFolder.Fields; !reflect.DeepEqual(got, wantFields) {
		t.Errorf("persisted fields: got %v, want %v", got, wantFields)
	}
	if got := config.prefs.PhotoFolder.Widths[core.ISOField]; got != 222 {
		t.Errorf("persisted ISO width: got %d, want 222", got)
	}

	restarted, err := core.NewExplorer(ctx, files, core.WithConfiguration(config), core.WithMetadataReader(reader))
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if _, err := restarted.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open after restart: %v", err)
	}
	waitMetadata(t, restarted)
	if got := restarted.VisibleFields(); !reflect.DeepEqual(got, wantFields) {
		t.Errorf("restored fields: got %v, want %v", got, wantFields)
	}
	if got := restarted.FieldWidth(core.ISOField); got != 222 {
		t.Errorf("restored ISO width: got %d, want 222", got)
	}
}

func TestExplorerFailedPreferenceSaveLeavesVisibleStateUnchanged(t *testing.T) {
	files := &testFS{flat: []core.FileInfo{{Name: "holiday.jpg", Path: "/p/holiday.jpg"}}}
	reader := metadataReaderFunc(func(context.Context, core.FileInfo) (core.Metadata, error) {
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	})
	config := &fakeConfiguration{saveErr: errors.New("disk full")}
	explorer, err := core.NewExplorer(context.Background(), files, core.WithConfiguration(config), core.WithMetadataReader(reader))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)
	before := explorer.VisibleFields()
	if err := explorer.SetProfileFields(ctx, core.PhotoFolderProfile, []core.MetadataField{core.NameField}); err == nil {
		t.Fatal("SetProfileFields with failing configuration: got no error")
	}
	if got := explorer.VisibleFields(); !reflect.DeepEqual(got, before) {
		t.Errorf("visible fields after failed save: got %v, want %v", got, before)
	}
}
