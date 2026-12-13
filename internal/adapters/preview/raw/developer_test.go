package raw_test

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

const rawFixture = "../../metadata/testdata/fixtures/RAW_CANON_R6.CR3"

func fixture(t *testing.T, name string) core.FileInfo {
	t.Helper()
	location := rawFixture
	if name != "" {
		location = name
	}
	info, err := os.Stat(location)
	if err != nil {
		t.Fatalf("stat RAW fixture: %v", err)
	}
	return core.FileInfo{Name: filepath.Base(location), Path: location, Size: info.Size()}
}

func develop(t *testing.T, developer *raw.Developer, file core.FileInfo) core.PreviewImage {
	t.Helper()
	got, err := developer.Render(context.Background(), core.PreviewRequest{
		File: file, Mode: core.PreviewDeveloped,
	})
	if errors.Is(err, preview.ErrDevelopmentUnavailable) {
		t.Skipf("LibRaw developer unavailable in this build: %v", err)
	}
	if err != nil {
		t.Fatalf("develop %s: %v", file.Name, err)
	}
	return got
}

func TestDevelopRAWUsesCameraSettingsOrientationAndHalfSize(t *testing.T) {
	developer := raw.New(localfs.New())
	file := fixture(t, "")
	got := develop(t, developer, file)

	if got.Mode != core.PreviewDeveloped || got.MIMEType != "image/jpeg" {
		t.Fatalf("developed preview: got %+v, want developed JPEG", got)
	}
	if !bytes.HasPrefix(got.Data, []byte{0xff, 0xd8, 0xff}) {
		t.Fatal("developed preview is not a JPEG")
	}
	decoded, err := jpeg.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("decode developed JPEG: %v", err)
	}
	// LibRaw reports a 3584x2386 raw area for this CC0 CR3, whose adjusted
	// half-size output is 1703x1135. Expected dimensions come from LibRaw's
	// own size metadata, independently of this adapter.
	if width, height := decoded.Bounds().Dx(), decoded.Bounds().Dy(); width != 1703 || height != 1135 {
		t.Errorf("developed dimensions: got %dx%d, want 1703x1135", width, height)
	}

	options := developer.Options()
	if !options.UseCameraWB || !options.UseCameraMatrix || options.OutputColor != raw.ColorSpaceSRGB || !options.HalfSize || options.UserFlip != -1 {
		t.Fatalf("development options: got %+v, want camera WB/matrix, sRGB, half size, camera orientation", options)
	}
}

func TestDevelopRAWOptionsAreAppliedToRenderedPixels(t *testing.T) {
	file := fixture(t, "")
	baseline := develop(t, raw.New(localfs.New()), file).Data

	cases := []struct {
		name    string
		options raw.Options
	}{
		{"camera white balance off", raw.Options{UseCameraWB: false}},
		{"camera colour matrix off", raw.Options{UseCameraMatrix: false}},
		{"Adobe RGB output instead of sRGB", raw.Options{OutputColor: raw.ColorSpaceAdobeRGB}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			options := raw.DefaultOptions()
			switch {
			case !tc.options.UseCameraWB:
				options.UseCameraWB = false
			case !tc.options.UseCameraMatrix:
				options.UseCameraMatrix = false
			case tc.options.OutputColor != 0:
				options.OutputColor = tc.options.OutputColor
			}
			got := develop(t, raw.New(localfs.New(), raw.WithOptions(options)), file).Data
			if bytes.Equal(got, baseline) {
				t.Error("development option did not change the rendered pixels")
			}
		})
	}
}

func TestDevelopRAWAcceptsEverySupportedRAWExtension(t *testing.T) {
	source := fixture(t, "")
	for _, ext := range []string{"cr2", "cr3", "nef", "arw", "dng", "raf", "rw2", "orf", "pef"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			name := filepath.Join(dir, "RAW."+ext)
			data, err := os.ReadFile(source.Path)
			if err != nil {
				t.Fatalf("read RAW fixture: %v", err)
			}
			if err := os.WriteFile(name, data, 0o600); err != nil {
				t.Fatalf("copy RAW fixture: %v", err)
			}
			file := core.FileInfo{Name: filepath.Base(name), Path: name, Size: int64(len(data))}
			got := develop(t, raw.New(localfs.New()), file)
			if !bytes.HasPrefix(got.Data, []byte{0xff, 0xd8, 0xff}) {
				t.Fatal("developed preview is not a JPEG")
			}
		})
	}
}

func TestDevelopRAWRejectsOrdinaryPhotoExtensions(t *testing.T) {
	for _, name := range []string{"photo.jpg", "photo.png", "photo.webp", "photo.gif"} {
		t.Run(name, func(t *testing.T) {
			_, err := raw.New(localfs.New()).Render(context.Background(), core.PreviewRequest{
				File: core.FileInfo{Name: name, Path: "unused"}, Mode: core.PreviewDeveloped,
			})
			if !errors.Is(err, raw.ErrNotRAW) {
				t.Fatalf("Render error for %s: got %v, want %v", name, err, raw.ErrNotRAW)
			}
		})
	}
}

func TestDevelopRAWFailsWithNoImageForCorruptInput(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "corrupt.CR3")
	data, err := os.ReadFile("../testdata/fixtures/corrupt.jpg")
	if err != nil {
		t.Fatalf("read corrupt fixture: %v", err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatalf("write corrupt fixture: %v", err)
	}
	developer := raw.New(localfs.New())
	got, err := developer.Render(context.Background(), core.PreviewRequest{
		File: core.FileInfo{Name: filepath.Base(name), Path: name}, Mode: core.PreviewDeveloped,
	})
	if errors.Is(err, preview.ErrDevelopmentUnavailable) {
		t.Skipf("LibRaw developer unavailable in this build: %v", err)
	}
	if err == nil {
		t.Fatalf("Render succeeded for corrupt RAW: %+v", got)
	}
	if len(got.Data) != 0 {
		t.Errorf("failed development returned %d image bytes", len(got.Data))
	}
}

func TestDevelopRAWRespectsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := raw.New(localfs.New()).Render(ctx, core.PreviewRequest{
		File: fixture(t, ""), Mode: core.PreviewDeveloped,
	})
	if err == nil {
		t.Fatal("Render succeeded with a cancelled context")
	}
}

func TestDevelopActionReplacesEmbeddedPreviewAndPreservesItOnFailure(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(preview.New(localfs.New(), preview.WithDeveloper(raw.New(localfs.New()))), nil)

	rawFile := fixture(t, "")
	embedded := panel.Focus(ctx, core.Entry{Name: rawFile.Name, Path: rawFile.Path}, true)
	if embedded.Placeholder || len(embedded.Image.Data) == 0 {
		t.Fatal("focused RAW Photo has no embedded preview")
	}
	developed := panel.Develop(ctx)
	// Status is empty only when the LibRaw build rendered the Photo; the ci
	// build reports ErrDevelopmentUnavailable and keeps the embedded preview.
	if developed.Status == "" {
		if developed.Mode != core.PreviewDeveloped {
			t.Errorf("development Mode: got %q, want %q", developed.Mode, core.PreviewDeveloped)
		}
		if bytes.Equal(developed.Image.Data, embedded.Image.Data) {
			t.Error("development did not replace the embedded preview")
		}
	}

	// A JPEG with a RAW extension has an embedded JPEG preview but cannot be
	// developed; the failed action must keep that preview and stay non-modal.
	dir := t.TempDir()
	name := filepath.Join(dir, "pretend.CR3")
	data, err := os.ReadFile("../testdata/fixtures/plain.jpg")
	if err != nil {
		t.Fatalf("read ordinary Photo fixture: %v", err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatalf("write ordinary Photo fixture: %v", err)
	}
	panel.Focus(ctx, core.Entry{Name: filepath.Base(name), Path: name}, true)
	before := panel.View()
	if before.Placeholder {
		t.Fatal("pretend RAW Photo has no embedded preview")
	}
	after := panel.Develop(ctx)
	if after.Placeholder || after.Mode != core.PreviewEmbedded {
		t.Fatalf("failed development lost the embedded preview: %+v", after)
	}
	if !bytes.Equal(after.Image.Data, before.Image.Data) {
		t.Error("failed development changed the embedded preview")
	}
	if after.Status == "" {
		t.Error("failed development did not report a status message")
	}
}

func TestDevelopRAWDownscalesToMaxEdgeBeforeEncoding(t *testing.T) {
	got := develop(t, raw.New(localfs.New(), raw.WithMaxEdge(800)), fixture(t, ""))
	config, err := jpeg.DecodeConfig(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("decode developed JPEG: %v", err)
	}
	// The half-size 1703x1135 development scaled to an 800 px long edge.
	if config.Width != 800 || config.Height != 533 {
		t.Errorf("developed dimensions: got %dx%d, want 800x533", config.Width, config.Height)
	}
}
