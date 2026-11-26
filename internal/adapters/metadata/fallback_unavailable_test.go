//go:build !cgo || ci

package metadata_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
)

func TestReaderReportsUnavailableLibRawForRAWPhoto(t *testing.T) {
	got, err := metadata.New(localfs.New()).Read(context.Background(), fixture("RAW_CANON_R6.CR3"))
	if !errors.Is(err, metadata.ErrLibRawUnavailable) {
		t.Fatalf("RAW metadata error: got %v, want ErrLibRawUnavailable", err)
	}
	if got.HasPhotoValues() {
		t.Errorf("unavailable LibRaw produced Photo values: %+v", got)
	}
}
