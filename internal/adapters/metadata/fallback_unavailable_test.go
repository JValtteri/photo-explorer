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
	if got.Camera != "Canon EOS R6" || got.DateTaken.IsZero() || got.Lens == "" || got.ISO != 100 || got.ExposureTime != 0.25 {
		t.Errorf("standard EXIF values are missing without LibRaw: %+v", got)
	}
}
