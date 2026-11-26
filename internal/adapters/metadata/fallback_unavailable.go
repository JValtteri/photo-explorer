//go:build !cgo || ci

package metadata

import (
	"context"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// defaultMetadataFallback is honest about a build without native LibRaw. It
// never substitutes a pure-Go parser that cannot interpret camera RAW values.
func defaultMetadataFallback(core.FileSystem) core.MetadataReader {
	return unavailableFallback{}
}

type unavailableFallback struct{}

var _ core.MetadataReader = unavailableFallback{}

func (unavailableFallback) Read(context.Context, core.FileInfo) (core.Metadata, error) {
	return core.Metadata{}, ErrLibRawUnavailable
}
