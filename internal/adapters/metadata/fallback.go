package metadata

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// TIFFFallback is an optional pure-Go fallback reading a small subset of
// standard TIFF tags. It cannot interpret camera RAW containers or maker notes
// and is never presented as LibRaw support; select it with WithTIFFFallback.
type TIFFFallback struct{ Files core.FileSystem }

var _ core.MetadataReader = TIFFFallback{}

// Read returns the TIFF subset that can be interpreted without a RAW decoder.
func (f TIFFFallback) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	data, err := readFilePrefix(ctx, f.Files, file, maxMetadataBytes)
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
