package core_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestExplorerAndPreviewPanelShareOneConfiguration(t *testing.T) {
	ctx := context.Background()
	files := fakeFileSystem{infos: []core.FileInfo{{Name: "photo.jpg", Path: "/p/photo.jpg"}}}
	reader := metadataReaderFunc(func(context.Context, core.FileInfo) (core.Metadata, error) {
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	})
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorerWithOptions(ctx, files, core.ExplorerOptions{
		Configuration:  config,
		MetadataReader: reader,
	})
	if err != nil {
		t.Fatalf("NewExplorerWithOptions: %v", err)
	}
	panel := core.NewPreviewPanel(nil, config)
	if err := panel.Load(ctx); err != nil {
		t.Fatalf("preview Load: %v", err)
	}

	// Interleave writes from both owners of Preferences. Each save must carry
	// the other owner's latest state forward instead of restoring a stale copy.
	if err := panel.SetFields(ctx, true, []core.MetadataField{core.ISOField, core.CameraField}); err != nil {
		t.Fatalf("preview SetFields: %v", err)
	}
	if err := explorer.SetProfileFields(ctx, core.PhotoFolderProfile, []core.MetadataField{core.NameField, core.ISOField}); err != nil {
		t.Fatalf("SetProfileFields: %v", err)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ISOField); err != nil {
		t.Fatalf("ClickFieldHeader: %v", err)
	}
	closed := false
	if err := panel.SetOpen(ctx, closed); err != nil {
		t.Fatalf("preview SetOpen: %v", err)
	}
	if err := panel.SetWidth(ctx, 380); err != nil {
		t.Fatalf("preview SetWidth: %v", err)
	}
	if err := explorer.SetFieldWidth(ctx, core.PhotoFolderProfile, core.ISOField, 222); err != nil {
		t.Fatalf("SetFieldWidth: %v", err)
	}

	wantDetail := []core.MetadataField{core.NameField, core.ISOField}
	wantPreview := []core.MetadataField{core.ISOField, core.CameraField}
	if got := config.prefs.PhotoFolder.Fields; !reflect.DeepEqual(got, wantDetail) {
		t.Errorf("persisted detail fields: got %v, want %v", got, wantDetail)
	}
	if got := config.prefs.PhotoFolder.Widths[core.ISOField]; got != 222 {
		t.Errorf("persisted ISO width: got %d, want 222", got)
	}
	if got, want := config.prefs.Sort, (core.SortState{Field: core.ISOField, Direction: core.SortAscending}); got != want {
		t.Errorf("persisted sort: got %+v, want %+v", got, want)
	}
	if got := config.prefs.PreviewPhotoFields; !reflect.DeepEqual(got, wantPreview) {
		t.Errorf("persisted preview fields: got %v, want %v", got, wantPreview)
	}
	if config.prefs.PreviewOpen == nil || *config.prefs.PreviewOpen {
		t.Errorf("persisted preview open state: got %+v, want false", config.prefs.PreviewOpen)
	}
	if got := config.prefs.PreviewWidth; got != 380 {
		t.Errorf("persisted preview width: got %v, want 380", got)
	}

	restarted, err := core.NewExplorerWithOptions(ctx, files, core.ExplorerOptions{
		Configuration:  config,
		MetadataReader: reader,
	})
	if err != nil {
		t.Fatalf("restart explorer: %v", err)
	}
	if _, err := restarted.Open(ctx, "/p"); err != nil {
		t.Fatalf("restart Open: %v", err)
	}
	if got := restarted.VisibleFields(); !reflect.DeepEqual(got, wantDetail) {
		t.Errorf("restored detail fields: got %v, want %v", got, wantDetail)
	}
	if got := restarted.FieldWidth(core.ISOField); got != 222 {
		t.Errorf("restored ISO width: got %d, want 222", got)
	}

	reloadedPanel := core.NewPreviewPanel(nil, config)
	if err := reloadedPanel.Load(ctx); err != nil {
		t.Fatalf("reload preview panel: %v", err)
	}
	if got := reloadedPanel.Fields(true); !reflect.DeepEqual(got, wantPreview) {
		t.Errorf("restored preview fields: got %v, want %v", got, wantPreview)
	}
	if reloadedPanel.Open() {
		t.Error("restored preview panel reopened")
	}
	if got := reloadedPanel.Width(); got != 380 {
		t.Errorf("restored preview width: got %v, want 380", got)
	}
}
