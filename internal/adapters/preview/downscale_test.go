package preview_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// gradient returns a width x height image with some structure so encoders
// produce realistic output.
func gradient(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x + y), 255})
		}
	}
	return img
}

func encodeTestJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode JPEG: %v", err)
	}
	return buffer.Bytes()
}

func encodeTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return buffer.Bytes()
}

func renderWith(t *testing.T, adapter *preview.Adapter, file core.FileInfo, mode core.PreviewMode) ([]byte, image.Point) {
	t.Helper()
	got, err := adapter.Render(context.Background(), core.PreviewRequest{File: file, Mode: mode})
	if err != nil {
		t.Fatalf("Render %s: %v", file.Name, err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("decode preview of %s: %v", file.Name, err)
	}
	return got.Data, image.Pt(config.Width, config.Height)
}

func TestPreviewsAreDownscaledToMaxLongEdge(t *testing.T) {
	for _, tc := range []struct {
		name string
		data func(t *testing.T) []byte
		want image.Point
	}{
		{"wide.jpg", func(t *testing.T) []byte { return encodeTestJPEG(t, gradient(400, 200)) }, image.Pt(100, 50)},
		{"tall.png", func(t *testing.T) []byte { return encodeTestPNG(t, gradient(150, 300)) }, image.Pt(50, 100)},
		// The embedded preview is stored 32x16 and rotated 90 degrees by the
		// RAW's Orientation 6: downscaling keeps the upright aspect ratio.
		{"rotated.dng", func(t *testing.T) []byte { return tiffRAW(t, 6) }, image.Pt(8, 16)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			maxEdge := 100
			if tc.name == "rotated.dng" {
				maxEdge = 16
			}
			file := writeTemp(t, tc.name, tc.data(t))
			adapter := preview.New(localfs.New(), preview.WithMaxEdge(maxEdge))
			_, got := renderWith(t, adapter, file, core.PreviewEmbedded)
			if got != tc.want {
				t.Errorf("preview size: got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDefaultMaxEdgeCoversHiDPIPreviewPanel(t *testing.T) {
	if preview.DefaultMaxEdge < 2048 {
		t.Errorf("DefaultMaxEdge = %d, want at least 2048", preview.DefaultMaxEdge)
	}
	file := writeTemp(t, "huge.jpg", encodeTestJPEG(t, gradient(preview.DefaultMaxEdge+500, 300)))
	_, got := renderWith(t, preview.New(localfs.New()), file, core.PreviewEmbedded)
	if got.X != preview.DefaultMaxEdge {
		t.Errorf("default long edge: got %v, want %d", got, preview.DefaultMaxEdge)
	}
}

func TestSmallPreviewsAreNotUpscaledOrReencoded(t *testing.T) {
	original := encodeTestJPEG(t, gradient(80, 40))
	file := writeTemp(t, "small.jpg", original)
	data, got := renderWith(t, preview.New(localfs.New(), preview.WithMaxEdge(100)), file, core.PreviewEmbedded)
	if got != image.Pt(80, 40) {
		t.Errorf("small preview size: got %v, want 80x40", got)
	}
	if !bytes.Equal(data, original) {
		t.Error("small JPEG preview was re-encoded")
	}
}

func TestDevelopedPreviewsFollowTheSameLimit(t *testing.T) {
	file := writeTemp(t, "photo.dng", tiffRAW(t, 1))

	large := encodeTestJPEG(t, gradient(300, 200))
	adapter := preview.New(localfs.New(), preview.WithMaxEdge(150), preview.WithDeveloper(rotatingDeveloper{large}))
	if _, got := renderWith(t, adapter, file, core.PreviewDeveloped); got != image.Pt(150, 100) {
		t.Errorf("developed preview size: got %v, want 150x100", got)
	}

	small := encodeTestJPEG(t, gradient(120, 80))
	adapter = preview.New(localfs.New(), preview.WithMaxEdge(150), preview.WithDeveloper(rotatingDeveloper{small}))
	if data, _ := renderWith(t, adapter, file, core.PreviewDeveloped); !bytes.Equal(data, small) {
		t.Error("small developed preview was re-encoded")
	}
}

func TestPreviewCacheIsBoundedByBytes(t *testing.T) {
	data := previewFixtureBytes(t)
	files := &countingFS{data: map[string][]byte{}, infos: map[string]core.FileInfo{}}
	requests := make(map[string]core.PreviewRequest)
	for _, name := range []string{"a.jpg", "b.jpg"} {
		info := core.FileInfo{Name: name, Path: name, Size: int64(len(data)), Modified: time.Unix(1, 0).UTC()}
		files.data[name] = data
		files.infos[name] = info
		requests[name] = core.PreviewRequest{File: info, Mode: core.PreviewEmbedded}
	}
	// Room for one preview only: the plain fixture is passed through as-is.
	adapter := preview.New(files, preview.WithCacheBytes(int64(len(data))))
	for _, name := range []string{"a.jpg", "a.jpg", "b.jpg", "a.jpg"} {
		if _, err := adapter.Render(context.Background(), requests[name]); err != nil {
			t.Fatalf("Render %s: %v", name, err)
		}
	}
	if files.opens != 3 {
		t.Errorf("Photo opens with one-preview byte budget: got %d, want 3", files.opens)
	}
}

// The real camera files are large and gitignored; when present they confirm
// a full-size CR2 preview is cached at display size.
func TestRealCR2PreviewIsDownscaled(t *testing.T) {
	location := filepath.Join("..", "..", "..", "test-data", "portrait.CR2")
	info, err := os.Stat(location)
	if err != nil {
		t.Skipf("local test-data file missing: %v", err)
	}
	file := core.FileInfo{Name: "portrait.CR2", Path: location, Size: info.Size(), Modified: info.ModTime()}
	start := time.Now()
	_, got := renderWith(t, preview.New(localfs.New()), file, core.PreviewEmbedded)
	t.Logf("rendered %v in %v", got, time.Since(start))
	if got.X > preview.DefaultMaxEdge || got.Y != preview.DefaultMaxEdge {
		t.Errorf("CR2 preview size: got %v, want long (vertical) edge %d", got, preview.DefaultMaxEdge)
	}
}
