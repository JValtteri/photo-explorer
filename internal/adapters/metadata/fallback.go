package metadata

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// TIFFFallback is the default normalised fallback used when no LibRaw reader
// is supplied. It reads a small subset of standard TIFF tags in pure Go and
// cannot interpret camera-specific RAW containers or maker notes. It is a
// documented fallback, not LibRaw support; pass a real LibRaw-normalised
// core.MetadataReader with WithRawFallback for full RAW coverage.
type TIFFFallback struct{}

var _ core.MetadataReader = TIFFFallback{}

// Read returns the TIFF subset that can be interpreted without a RAW decoder.
func (TIFFFallback) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	data, err := readPrefix(file.Path)
	if err != nil {
		return core.Metadata{}, err
	}
	if len(data) < 8 || (string(data[:2]) != "II" && string(data[:2]) != "MM") ||
		binary.LittleEndian.Uint16(data[2:4]) != 42 && binary.BigEndian.Uint16(data[2:4]) != 42 {
		return core.Metadata{}, fmt.Errorf("%s is not a standard TIFF-based Photo", file.Name)
	}
	metadata, err := readTIFF(data)
	if err != nil {
		return core.Metadata{}, err
	}
	return core.Metadata{
		Camera:     metadata.Camera,
		DateTaken:  metadata.DateTaken,
		Resolution: metadata.Resolution,
	}, nil
}
