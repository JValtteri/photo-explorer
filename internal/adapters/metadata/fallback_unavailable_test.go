//go:build !cgo || ci

package metadata_test

import (
	"context"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
)

func TestReaderUsesStandardEXIFWithoutLibRawForRAWPhoto(t *testing.T) {
	got, err := metadata.New(localfs.New()).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("Read RAW Photo without LibRaw: %v", err)
	}
	if got.Camera != "Canon EOS R6" || got.DateTaken.IsZero() {
		t.Errorf("standard EXIF values are missing without LibRaw: %+v", got)
	}
	if got.Lens != "" || got.ISO != 0 || got.ExposureTime != 0 {
		t.Errorf("LibRaw-normalised-only values should be blank: %+v", got)
	}
}
