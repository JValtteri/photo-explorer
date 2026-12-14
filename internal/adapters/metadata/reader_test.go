package metadata_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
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

func TestReaderTakesCompleteRAWMetadataFromEXIFWithoutFallback(t *testing.T) {
	fallback := &countingFallback{metadata: core.Metadata{
		Camera: "Fallback Camera", ISO: 400, ExposureTime: 1.0 / 125,
	}}
	got, err := metadata.New(localfs.New(), metadata.WithRawFallback(fallback)).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("Read RAW Photo: %v", err)
	}
	want := core.Metadata{
		DateTaken:    time.Date(2021, 5, 12, 12, 21, 21, 0, time.UTC),
		Camera:       "Canon EOS R6",
		Lens:         "RF70-200mm F2.8 L IS USM",
		FocalLength:  200,
		ExposureTime: 0.25,
		ISO:          100,
		Aperture:     25,
		Resolution:   core.Resolution{Width: 3408, Height: 2272},
	}
	if got != want {
		t.Errorf("CR3 EXIF values:\n got %+v\nwant %+v", got, want)
	}
	if fallback.calls != 0 {
		t.Errorf("fallback was called %d times although EXIF supplied every Photo field", fallback.calls)
	}
}

func TestReaderUsesNormalisedFallbackWhenEXIFCannotReadRAWPhoto(t *testing.T) {
	data := []byte("FUJIFILMCCD-RAW not readable by the EXIF pass")
	files := &recordingFS{data: map[string][]byte{"photo.RAF": data}}
	info := files.info("photo.RAF", data)
	fallback := &countingFallback{metadata: core.Metadata{
		Camera: "FUJIFILM X-T4", ISO: 400, ExposureTime: 1.0 / 125,
	}}
	got, err := metadata.New(files, metadata.WithRawFallback(fallback)).Read(context.Background(), info)
	if err != nil {
		t.Fatalf("Read RAW Photo: %v", err)
	}
	if got.Camera != "FUJIFILM X-T4" || got.ISO != 400 || got.ExposureTime != 1.0/125 {
		t.Errorf("normalised fallback values: got %+v", got)
	}
	if fallback.calls != 1 {
		t.Errorf("fallback calls: got %d, want 1", fallback.calls)
	}
}

func TestReaderReadsLargeRAWMetadataWithoutReadingWholeFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("read fixture for test: %v", err)
	}
	files := &recordingFS{data: map[string][]byte{"photo.CR3": data}}
	info := files.info("photo.CR3", data)
	got, err := metadata.New(files, metadata.WithRawFallback(fakeFallback{})).Read(context.Background(), info)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Camera != "Canon EOS R6" {
		t.Errorf("Camera: got %q", got.Camera)
	}
	if files.read == 0 || files.read > int64(len(data))/10 {
		t.Errorf("read %d of %d bytes; want a small part of the File", files.read, len(data))
	}
}

func TestReaderReadsLocalCR2Photos(t *testing.T) {
	cases := []struct {
		name     string
		taken    time.Time
		exposure float64
	}{
		{"portrait.CR2", time.Date(2026, 12, 13, 23, 36, 58, 0, time.UTC), 1.0 / 10},
		{"landscape.CR2", time.Date(2026, 12, 13, 23, 36, 52, 0, time.UTC), 1.0 / 13},
	}
	for _, c := range cases {
		location := filepath.Join("..", "..", "..", "test-data", c.name)
		stat, err := os.Stat(location)
		if err != nil {
			t.Logf("skipping %s: %v", c.name, err)
			continue
		}
		info := core.FileInfo{Name: c.name, Path: location, Size: stat.Size()}
		got, err := metadata.New(localfs.New(), metadata.WithRawFallback(fakeFallback{})).Read(context.Background(), info)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		want := core.Metadata{
			DateTaken:    c.taken,
			Camera:       "Canon EOS 70D",
			Lens:         "EF70-200mm f/2.8L IS USM",
			FocalLength:  70,
			ExposureTime: c.exposure,
			ISO:          12800,
			Aperture:     2.8,
			Resolution:   core.Resolution{Width: 5472, Height: 3648},
		}
		if got != want {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, want)
		}
	}
}

type countingFallback struct {
	metadata core.Metadata
	calls    int
}

func (f *countingFallback) Read(context.Context, core.FileInfo) (core.Metadata, error) {
	f.calls++
	return f.metadata, nil
}

func TestReaderLeavesFieldsBlankForUnsupportedCorruptAndEmbeddedPreviewEXIF(t *testing.T) {
	reader := metadata.New(localfs.New())
	for _, tc := range []struct {
		name       string
		noMetadata bool
	}{
		{"notes.txt", false},
		{"corrupt.jpg", false},
		{"plain.jpg", true},
		{"preview-only.jpg", true},
	} {
		got, err := reader.Read(context.Background(), fixture(tc.name))
		if err == nil {
			t.Errorf("%s: got no error, want a graceful failure", tc.name)
		}
		if errors.Is(err, core.ErrNoPhotoMetadata) != tc.noMetadata {
			t.Errorf("%s: error %v, want ErrNoPhotoMetadata=%v", tc.name, err, tc.noMetadata)
		}
		if got.HasPhotoValues() {
			t.Errorf("%s: got Photo Metadata Fields: %+v", tc.name, got)
		}
	}
}

// A PNG or JPEG without EXIF is a Photo without Photo metadata, not a read
// error, with or without LibRaw in the build.
func TestReaderReportsEXIFLessPhotosAsNoPhotoMetadata(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var pngData, jpegData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, img, nil); err != nil {
		t.Fatal(err)
	}
	fallbacks := map[string]metadata.Option{
		"no LibRaw": metadata.WithRawFallback(errFallback{metadata.ErrLibRawUnavailable}),
		"not RAW":   metadata.WithRawFallback(errFallback{metadata.ErrNotRAW}),
		"no values": metadata.WithRawFallback(fakeFallback{}),
		"default":   func(*metadata.Reader) {},
	}
	for label, option := range fallbacks {
		for name, data := range map[string][]byte{"shot.png": pngData.Bytes(), "plain.jpg": jpegData.Bytes()} {
			files := &recordingFS{data: map[string][]byte{name: data}}
			info := files.info(name, data)
			files.infos = map[string]core.FileInfo{info.Path: info}
			got, err := metadata.New(files, option).Read(context.Background(), info)
			if !errors.Is(err, core.ErrNoPhotoMetadata) {
				t.Errorf("%s, %s: error %v, want ErrNoPhotoMetadata", label, name, err)
			}
			if got.HasPhotoValues() {
				t.Errorf("%s, %s: got Photo Metadata Fields %+v", label, name, got)
			}
		}
	}
}

// A RAW Photo that LibRaw would have read is still a read error when this
// build has no LibRaw.
func TestReaderKeepsMissingLibRawAsErrorForRAWWithoutEXIF(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	files := &recordingFS{data: map[string][]byte{"odd.CR2": data.Bytes()}}
	info := files.info("odd.CR2", data.Bytes())
	files.infos = map[string]core.FileInfo{info.Path: info}
	_, err := metadata.New(files, metadata.WithRawFallback(errFallback{metadata.ErrLibRawUnavailable})).Read(context.Background(), info)
	if err == nil || errors.Is(err, core.ErrNoPhotoMetadata) {
		t.Errorf("error %v, want a read error", err)
	}
}

type errFallback struct{ err error }

func (f errFallback) Read(context.Context, core.FileInfo) (core.Metadata, error) {
	return core.Metadata{}, f.err
}
