package core_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type modePreviewer struct {
	embedded     core.PreviewImage
	embeddedErr  error
	developed    core.PreviewImage
	developedErr error
	requests     []core.PreviewRequest
}

func (p *modePreviewer) Render(_ context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	p.requests = append(p.requests, request)
	if request.RequestedMode() == core.PreviewDeveloped {
		return p.developed, p.developedErr
	}
	return p.embedded, p.embeddedErr
}

type memoryConfiguration struct {
	prefs core.Preferences
	saves int
}

func (c *memoryConfiguration) Load(context.Context) (core.Preferences, error) {
	return c.prefs, nil
}

func (c *memoryConfiguration) Save(_ context.Context, prefs core.Preferences) error {
	c.prefs = prefs
	c.saves++
	return nil
}

func photoEntry() core.Entry {
	return core.Entry{
		Name: "IMG_1234.CR3",
		Path: "/photos/IMG_1234.CR3",
		Kind: core.FileKind,
		Metadata: core.Metadata{
			Name:         "IMG_1234.CR3",
			Type:         "CR3 Photo",
			Size:         5 << 20,
			Created:      time.Date(2021, 5, 12, 13, 0, 0, 0, time.UTC),
			Modified:     time.Date(2021, 5, 13, 9, 30, 0, 0, time.UTC),
			Owner:        "valtteri",
			DateTaken:    time.Date(2021, 5, 12, 12, 21, 21, 0, time.UTC),
			Camera:       "Canon EOS R6",
			Lens:         "RF24-70mm F2.8 L IS USM",
			ExposureTime: 1.0 / 125,
			ISO:          400,
			Aperture:     2.8,
			Resolution:   core.Resolution{Width: 3424, Height: 2288},
		},
	}
}

func previewTexts(fields []core.PreviewField) []string {
	texts := make([]string, len(fields))
	for i, field := range fields {
		texts[i] = string(field.Name) + "=" + field.Text
	}
	return texts
}

func TestPreviewPanelShowsFocusedPhotoMetadataInDefaultOrder(t *testing.T) {
	image := core.PreviewImage{Data: []byte("jpeg"), MIMEType: "image/jpeg", Mode: core.PreviewEmbedded}
	config := &memoryConfiguration{}
	panel := core.NewPreviewPanel(&modePreviewer{embedded: image}, config)
	if err := panel.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}

	view := panel.Focus(context.Background(), photoEntry(), true)
	want := []string{
		"Date Taken=2021-05-12 12:21:21",
		"Camera=Canon EOS R6",
		"Lens=RF24-70mm F2.8 L IS USM",
		"Exposure Time=1/125 s",
		"ISO=400",
		"Aperture=f/2.8",
		"Resolution=3424 × 2288",
	}
	if got := previewTexts(view.Fields); !reflect.DeepEqual(got, want) {
		t.Fatalf("preview fields:\n got: %q\nwant: %q", got, want)
	}
	if !bytes.Equal(view.Image.Data, image.Data) {
		t.Errorf("preview image: got %q, want %q", view.Image.Data, image.Data)
	}
	if view.Placeholder || view.Status != "" {
		t.Errorf("unexpected placeholder or status: %+v", view)
	}
}

func TestPreviewPanelUsesRegularFolderDefaultsForNonPhotoFolder(t *testing.T) {
	config := &memoryConfiguration{}
	panel := core.NewPreviewPanel(&modePreviewer{}, config)
	if err := panel.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}

	view := panel.Focus(context.Background(), photoEntry(), false)
	want := []string{
		"Size=5.0 MiB",
		"Created=2021-05-12 13:00:00",
		"Modified=2021-05-13 09:30:00",
		"Owner=valtteri",
	}
	if got := previewTexts(view.Fields); !reflect.DeepEqual(got, want) {
		t.Fatalf("regular preview fields:\n got: %q\nwant: %q", got, want)
	}
}

func TestPreviewPanelPersistsOpenStateAndWidthAcrossReload(t *testing.T) {
	ctx := context.Background()
	config := &memoryConfiguration{}
	panel := core.NewPreviewPanel(&modePreviewer{}, config)
	if err := panel.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !panel.Open() {
		t.Fatal("preview panel should start open")
	}
	if panel.Width() != core.DefaultPreviewWidth {
		t.Fatalf("default width: got %v, want %v", panel.Width(), core.DefaultPreviewWidth)
	}
	if err := panel.SetOpen(ctx, false); err != nil {
		t.Fatalf("SetOpen: %v", err)
	}
	if err := panel.SetWidth(ctx, 380.5); err != nil {
		t.Fatalf("SetWidth: %v", err)
	}

	reloaded := core.NewPreviewPanel(&modePreviewer{}, config)
	if err := reloaded.Load(ctx); err != nil {
		t.Fatalf("Load after reload: %v", err)
	}
	if reloaded.Open() {
		t.Error("collapsed panel reopened after reload")
	}
	if reloaded.Width() != 380.5 {
		t.Errorf("width after reload: got %v, want 380.5", reloaded.Width())
	}
	if config.saves < 2 {
		t.Errorf("state was not persisted: %d saves", config.saves)
	}
}

func TestPreviewPanelFieldListsAreIndependentAndPersistChanges(t *testing.T) {
	ctx := context.Background()
	config := &memoryConfiguration{}
	panel := core.NewPreviewPanel(&modePreviewer{}, config)
	if err := panel.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if err := panel.SetFields(ctx, true, []core.MetadataField{core.ISOField, core.CameraField}); err != nil {
		t.Fatalf("SetFields: %v", err)
	}
	if err := panel.AddField(ctx, true, core.LensField); err != nil {
		t.Fatalf("AddField: %v", err)
	}
	if err := panel.MoveField(ctx, true, core.LensField, -2); err != nil {
		t.Fatalf("MoveField: %v", err)
	}
	if err := panel.RemoveField(ctx, true, core.CameraField); err != nil {
		t.Fatalf("RemoveField: %v", err)
	}

	wantPhoto := []core.MetadataField{core.LensField, core.ISOField}
	if got := panel.Fields(true); !reflect.DeepEqual(got, wantPhoto) {
		t.Fatalf("Photo preview fields: got %q, want %q", got, wantPhoto)
	}
	wantRegular := []core.MetadataField{core.SizeField, core.CreatedField, core.ModifiedField, core.OwnerField}
	if got := panel.Fields(false); !reflect.DeepEqual(got, wantRegular) {
		t.Fatalf("Regular preview fields changed with Photo fields: got %q, want %q", got, wantRegular)
	}

	reloaded := core.NewPreviewPanel(&modePreviewer{}, config)
	if err := reloaded.Load(ctx); err != nil {
		t.Fatalf("Load after reload: %v", err)
	}
	if got := reloaded.Fields(true); !reflect.DeepEqual(got, wantPhoto) {
		t.Fatalf("persisted Photo preview fields: got %q, want %q", got, wantPhoto)
	}
	if got := config.prefs.PreviewRegularFields; !reflect.DeepEqual(got, wantRegular) {
		t.Fatalf("persisted Regular preview fields: got %q, want %q", got, wantRegular)
	}
}

func TestPreviewPanelShowsPlaceholderAndStatusForFailedPreview(t *testing.T) {
	config := &memoryConfiguration{}
	previewer := &modePreviewer{embeddedErr: errors.New("corrupt Photo")}
	panel := core.NewPreviewPanel(previewer, config)
	if err := panel.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}

	view := panel.Focus(context.Background(), photoEntry(), true)
	if !view.Placeholder {
		t.Fatal("failed preview did not show a placeholder")
	}
	if !strings.Contains(view.Status, "corrupt Photo") {
		t.Errorf("status did not report the failure: %q", view.Status)
	}
	if len(view.Fields) != len(core.DefaultPreviewPhotoFields) {
		t.Errorf("metadata fields were lost: %+v", view.Fields)
	}
}

func TestPreviewPanelDevelopKeepsEmbeddedImageOnFailure(t *testing.T) {
	embedded := core.PreviewImage{Data: []byte("embedded"), MIMEType: "image/jpeg"}
	previewer := &modePreviewer{
		embedded:     embedded,
		developedErr: errors.New("development failed"),
	}
	panel := core.NewPreviewPanel(previewer, &memoryConfiguration{})
	if err := panel.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}
	panel.Focus(context.Background(), photoEntry(), true)

	view := panel.Develop(context.Background())
	if view.Mode != core.PreviewEmbedded {
		t.Errorf("Mode after failed development: got %q, want %q", view.Mode, core.PreviewEmbedded)
	}
	if !bytes.Equal(view.Image.Data, embedded.Data) {
		t.Errorf("embedded preview was lost: got %q", view.Image.Data)
	}
	if !strings.Contains(view.Status, "development failed") {
		t.Errorf("status did not report the failure: %q", view.Status)
	}
}

func TestPreviewPanelDevelopUsesDeveloperForFocusedRAWPhoto(t *testing.T) {
	developed := core.PreviewImage{Data: []byte("developed"), MIMEType: "image/jpeg"}
	previewer := &modePreviewer{developed: developed}
	panel := core.NewPreviewPanel(previewer, &memoryConfiguration{})
	if err := panel.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}
	panel.Focus(context.Background(), photoEntry(), true)

	view := panel.Develop(context.Background())
	if view.Mode != core.PreviewDeveloped {
		t.Errorf("Mode: got %q, want %q", view.Mode, core.PreviewDeveloped)
	}
	if !bytes.Equal(view.Image.Data, developed.Data) {
		t.Errorf("developed image: got %q, want %q", view.Image.Data, developed.Data)
	}
	if view.Placeholder || view.Status != "" {
		t.Errorf("unexpected placeholder or status: %+v", view)
	}
	if len(previewer.requests) != 2 || previewer.requests[1].Mode != core.PreviewDeveloped {
		t.Errorf("developer requests: %+v", previewer.requests)
	}
}
