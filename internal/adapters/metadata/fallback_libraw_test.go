//go:build cgo && !ci

package metadata_test

import (
	"context"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
)

func TestRealLibRawFallbackNormalisesRAWPhoto(t *testing.T) {
	got, err := metadata.LibRawFallback(localfs.New()).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("Read RAW Photo through LibRaw: %v", err)
	}
	if got.Camera != "Canon EOS R6" {
		t.Errorf("Camera: got %q, want Canon EOS R6", got.Camera)
	}
	if got.Lens != "RF70-200mm F2.8 L IS USM" {
		t.Errorf("Lens: got %q", got.Lens)
	}
	if got.ISO != 100 {
		t.Errorf("ISO: got %d, want 100", got.ISO)
	}
	if got.ExposureTime != 0.25 {
		t.Errorf("Exposure Time: got %v s, want 0.25 s", got.ExposureTime)
	}
	if got.Aperture != 25 {
		t.Errorf("Aperture: got %v, want 25", got.Aperture)
	}
	if got.FocalLength != 200 {
		t.Errorf("Focal Length: got %v mm, want 200 mm", got.FocalLength)
	}
	// LibRaw's normalised timestamp depends on the process timezone, which
	// is why the Reader prefers the standard EXIF wall-clock value.
	if got.DateTaken.IsZero() {
		t.Error("Date Taken: got blank")
	}
}
