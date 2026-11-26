package preview_test

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview/raw"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestEmbeddedPreviewRendersOrdinaryPhotosAsJPEG(t *testing.T) {
	for _, name := range []string{"plain.jpg", "gradient.png", "gradient.gif", "gradient.webp"} {
		t.Run(name, func(t *testing.T) {
			got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{
				File: localFixture(name),
				Mode: core.PreviewEmbedded,
			})
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if got.MIMEType != "image/jpeg" {
				t.Errorf("MIMEType: got %q, want image/jpeg", got.MIMEType)
			}
			image, err := jpeg.Decode(bytes.NewReader(got.Data))
			if err != nil {
				t.Fatalf("decode preview: %v", err)
			}
			if image.Bounds().Empty() {
				t.Fatal("preview has no pixels")
			}
			if name != "plain.jpg" && (image.Bounds().Dx() != 16 || image.Bounds().Dy() != 16) {
				t.Errorf("preview dimensions: got %v, want 16x16", image.Bounds())
			}
		})
	}
}

func TestEmbeddedPreviewFailsGracefullyForUnsupportedAndCorruptPhotos(t *testing.T) {
	for _, name := range []string{"notes.txt", "corrupt.jpg"} {
		t.Run(name, func(t *testing.T) {
			got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{File: localFixture(name)})
			if err == nil {
				t.Fatalf("Render succeeded for %s: %+v", name, got)
			}
			if got.Data != nil {
				t.Errorf("failed preview returned data: %d bytes", len(got.Data))
			}
		})
	}
}

type stubDeveloper struct {
	called bool
	mode   core.PreviewMode
}

func (d *stubDeveloper) Render(_ context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	d.called = true
	d.mode = request.Mode
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "plain.jpg"))
	if err != nil {
		return core.PreviewImage{}, err
	}
	return core.PreviewImage{Data: data, MIMEType: "image/jpeg"}, nil
}

func TestDevelopedPreviewUsesInjectedDeveloperAndKeepsMode(t *testing.T) {
	developer := &stubDeveloper{}
	got, err := preview.New(localfs.New(), preview.WithDeveloper(developer)).Render(context.Background(), core.PreviewRequest{
		File: metadataFixture("RAW_CANON_R6.CR3"),
		Mode: core.PreviewDeveloped,
	})
	if err != nil {
		t.Fatalf("Render developed preview: %v", err)
	}
	if !developer.called {
		t.Fatal("developer was not called")
	}
	if developer.mode != core.PreviewDeveloped {
		t.Errorf("developer Mode: got %q, want %q", developer.mode, core.PreviewDeveloped)
	}
	if got.Mode != core.PreviewDeveloped {
		t.Errorf("Preview Mode: got %q, want %q", got.Mode, core.PreviewDeveloped)
	}
}

func TestDevelopedPreviewIsUnavailableWithoutDeveloper(t *testing.T) {
	got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{
		File: metadataFixture("RAW_CANON_R6.CR3"),
		Mode: core.PreviewDeveloped,
	})
	if err == nil {
		t.Fatalf("Render succeeded without a developer: %+v", got)
	}
	if got.Data != nil {
		t.Errorf("failed preview returned data: %d bytes", len(got.Data))
	}
}

func TestPreviewAdapterWithLibRawDeveloperDevelopsRAWWithoutChangingOrdinaryPreviews(t *testing.T) {
	adapter := preview.New(localfs.New(), preview.WithDeveloper(raw.New(localfs.New())))
	ctx := context.Background()

	developed, err := adapter.Render(ctx, core.PreviewRequest{
		File: metadataFixture("RAW_CANON_R6.CR3"), Mode: core.PreviewDeveloped,
	})
	if errors.Is(err, preview.ErrDevelopmentUnavailable) {
		t.Skipf("LibRaw developer unavailable in this build: %v", err)
	}
	if err != nil {
		t.Fatalf("develop RAW Photo: %v", err)
	}
	image, err := jpeg.Decode(bytes.NewReader(developed.Data))
	if err != nil {
		t.Fatalf("decode developed preview: %v", err)
	}
	if width, height := image.Bounds().Dx(), image.Bounds().Dy(); width != 1703 || height != 1135 {
		t.Errorf("developed dimensions: got %dx%d, want 1703x1135", width, height)
	}

	embedded, err := adapter.Render(ctx, core.PreviewRequest{File: localFixture("plain.jpg")})
	if err != nil {
		t.Fatalf("embedded JPEG preview changed: %v", err)
	}
	if !bytes.Equal(embedded.Data, readFixture(t, "plain.jpg")) {
		t.Error("ordinary JPEG preview was transcoded")
	}
	if _, err := adapter.Render(ctx, core.PreviewRequest{
		File: localFixture("plain.jpg"), Mode: core.PreviewDeveloped,
	}); !errors.Is(err, raw.ErrNotRAW) {
		t.Fatalf("developing an ordinary Photo: got %v, want %v", err, raw.ErrNotRAW)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}
