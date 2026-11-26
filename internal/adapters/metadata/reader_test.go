package metadata_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func fixture(name string) core.FileInfo {
	location := filepath.Join("testdata", "fixtures", name)
	info, err := os.Stat(location)
	if err != nil {
		panic(err)
	}
	return core.FileInfo{
		Name: name, Path: location, Size: info.Size(), Modified: info.ModTime(),
	}
}

func TestReaderExtractsCanonicalEXIFValues(t *testing.T) {
	got, err := metadata.New(localfs.New()).Read(context.Background(), fixture("canon.jpg"))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	wantTaken := time.Date(2025, 12, 9, 15, 47, 2, 0, time.UTC)
	if !got.DateTaken.Equal(wantTaken) {
		t.Errorf("Date Taken: got %v, want %v", got.DateTaken, wantTaken)
	}
	if got.Camera != "Canon EOS R6 Mark III" {
		t.Errorf("Camera: got %q", got.Camera)
	}
	if got.Lens != "RF24-70mm F2.8 L IS USM" {
		t.Errorf("Lens: got %q", got.Lens)
	}
	if got.FocalLength != 28 {
		t.Errorf("Focal Length: got %v mm, want 28 mm", got.FocalLength)
	}
	if got.ExposureTime != 1.0/80 {
		t.Errorf("Exposure Time: got %v s, want 1/80 s", got.ExposureTime)
	}
	if got.ISO != 100 {
		t.Errorf("ISO: got %d, want 100", got.ISO)
	}
	if got.Aperture != 2.8 {
		t.Errorf("Aperture: got %v, want f/2.8", got.Aperture)
	}
	if got.Resolution != (core.Resolution{Width: 6960, Height: 4640}) {
		t.Errorf("Resolution: got %+v, want 6960 × 4640", got.Resolution)
	}
	if got.FieldText(core.ExposureTimeField) != "1/80 s" {
		t.Errorf("Exposure Time display: got %q", got.FieldText(core.ExposureTimeField))
	}
	if got.FieldText(core.ApertureField) != "f/2.8" {
		t.Errorf("Aperture display: got %q", got.FieldText(core.ApertureField))
	}
	if got.FieldText(core.DateTakenField) != "2025-12-09 15:47:02" {
		t.Errorf("Date Taken display: got %q", got.FieldText(core.DateTakenField))
	}
	if !got.Created.IsZero() {
		t.Errorf("Created: got %v, want blank (no birth time from a metadata adapter)", got.Created)
	}
}

func TestReaderReadsThroughFileSystemPort(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "canon.jpg"))
	if err != nil {
		t.Fatalf("read fixture for test: %v", err)
	}
	files := &recordingFS{data: map[string][]byte{"canon.jpg": data}}
	info := files.info("canon.jpg", data)
	files.infos = map[string]core.FileInfo{info.Path: info}

	got, err := metadata.New(files, metadata.WithRawFallback(fakeFallback{})).Read(context.Background(), info)
	if err != nil {
		t.Fatalf("Read through FileSystem port: %v", err)
	}
	if got.Camera != "Canon EOS R6 Mark III" {
		t.Errorf("Camera through port: got %q", got.Camera)
	}
	if files.opens == 0 {
		t.Error("metadata adapter did not open the Photo through the FileSystem port")
	}
}

type fakeFallback struct{ metadata core.Metadata }

func (f fakeFallback) Read(context.Context, core.FileInfo) (core.Metadata, error) {
	return f.metadata, nil
}

func TestReaderPrefersEXIFOverFallbackAndFillsMissingFields(t *testing.T) {
	fallback := fakeFallback{metadata: core.Metadata{
		DateTaken:    time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC),
		Camera:       "Fallback Camera",
		Lens:         "Fallback Lens",
		FocalLength:  999,
		ExposureTime: 1.0 / 2,
		ISO:          9999,
		Aperture:     16,
		Resolution:   core.Resolution{Width: 1, Height: 1},
	}}
	reader := metadata.New(localfs.New(), metadata.WithRawFallback(fallback))

	exifFirst, err := reader.Read(context.Background(), fixture("canon.jpg"))
	if err != nil {
		t.Fatalf("Read canon.jpg: %v", err)
	}
	if exifFirst.Camera != "Canon EOS R6 Mark III" || exifFirst.ISO != 100 || exifFirst.ExposureTime != 1.0/80 {
		t.Errorf("EXIF values were overridden by the fallback: %+v", exifFirst)
	}

	fallbackOnly, err := reader.Read(context.Background(), fixture("plain.jpg"))
	if err != nil {
		t.Fatalf("Read plain.jpg: %v", err)
	}
	if fallbackOnly.Camera != "Fallback Camera" || fallbackOnly.ISO != 9999 || fallbackOnly.Resolution.Width != 1 {
		t.Errorf("missing EXIF values were not filled by the fallback: %+v", fallbackOnly)
	}
}

func TestReaderReadsCR3StandardEXIFWithTimezoneOffset(t *testing.T) {
	got, err := metadata.New(localfs.New()).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("Read RAW Photo: %v", err)
	}
	wantTaken := time.Date(2021, 5, 12, 12, 21, 21, 0, time.UTC)
	if !got.DateTaken.Equal(wantTaken) {
		t.Errorf("Date Taken: got %v, want %v", got.DateTaken, wantTaken)
	}
	if got.Camera != "Canon EOS R6" {
		t.Errorf("Camera: got %q, want Canon EOS R6", got.Camera)
	}
}

func TestReaderUsesNormalisedFallbackForRAWPhoto(t *testing.T) {
	fallback := fakeFallback{metadata: core.Metadata{
		DateTaken:    time.Date(2021, 5, 12, 12, 21, 21, 0, time.UTC),
		Camera:       "Canon EOS R6",
		ISO:          400,
		ExposureTime: 1.0 / 125,
		Aperture:     2.8,
		Resolution:   core.Resolution{Width: 3424, Height: 2288},
	}}
	got, err := metadata.New(localfs.New(), metadata.WithRawFallback(fallback)).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("Read RAW Photo: %v", err)
	}
	if got.Camera != "Canon EOS R6" || got.ISO != 400 || got.ExposureTime != 1.0/125 {
		t.Errorf("normalised fallback values: got %+v", got)
	}
}

func TestReaderLeavesFieldsBlankForUnsupportedCorruptAndEmbeddedPreviewEXIF(t *testing.T) {
	reader := metadata.New(localfs.New())
	for _, name := range []string{"notes.txt", "corrupt.jpg", "plain.jpg", "preview-only.jpg"} {
		got, err := reader.Read(context.Background(), fixture(name))
		if err == nil {
			t.Errorf("%s: got no error, want a graceful failure", name)
		}
		if got.HasPhotoValues() {
			t.Errorf("%s: got Photo Metadata Fields: %+v", name, got)
		}
	}
}
