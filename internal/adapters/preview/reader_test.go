package preview_test

import (
	"bytes"
	"context"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func metadataFixture(name string) core.FileInfo {
	location := filepath.Join("..", "metadata", "testdata", "fixtures", name)
	info, err := os.Stat(location)
	if err != nil {
		panic(err)
	}
	return core.FileInfo{
		Name: name, Path: location, Size: info.Size(), Modified: info.ModTime(),
	}
}

func localFixture(name string) core.FileInfo {
	location := filepath.Join("testdata", "fixtures", name)
	info, err := os.Stat(location)
	if err != nil {
		panic(err)
	}
	return core.FileInfo{
		Name: name, Path: location, Size: info.Size(), Modified: info.ModTime(),
	}
}

func TestEmbeddedPreviewExtractsCameraJPEGFromRAWPhoto(t *testing.T) {
	got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{
		File: metadataFixture("RAW_CANON_R6.CR3"),
		Mode: core.PreviewEmbedded,
	})
	if err != nil {
		t.Fatalf("Render embedded preview: %v", err)
	}
	if got.Mode != core.PreviewEmbedded {
		t.Errorf("Preview Mode: got %q, want %q", got.Mode, core.PreviewEmbedded)
	}
	if got.MIMEType != "image/jpeg" {
		t.Fatalf("Preview MIMEType: got %q, want image/jpeg", got.MIMEType)
	}
	if !bytes.HasPrefix(got.Data, []byte{0xff, 0xd8, 0xff}) {
		t.Fatalf("Preview data does not start with a JPEG marker")
	}
	image, err := jpeg.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("Decode embedded JPEG: %v", err)
	}
	if image.Bounds().Empty() {
		t.Fatalf("embedded JPEG has no pixels")
	}
}
