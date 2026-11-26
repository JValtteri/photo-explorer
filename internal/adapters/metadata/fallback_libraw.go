//go:build cgo && !ci

package metadata

import (
	"context"
	"fmt"
	"strings"
	"time"

	libraw "github.com/strawberryworks/go-libraw/pkg/libraw"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// defaultMetadataFallback is LibRaw in a native build. It reads RAW files
// through the FileSystem port and maps LibRaw's normalised values into the
// canonical Metadata Fields used by core.
func defaultMetadataFallback(files core.FileSystem) core.MetadataReader {
	return libRawFallback{files: files}
}

type libRawFallback struct{ files core.FileSystem }

var _ core.MetadataReader = libRawFallback{}

func (f libRawFallback) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	if !core.IsRawName(file.Name) {
		return core.Metadata{}, fmt.Errorf("%w: %s", ErrNotRAW, file.Name)
	}
	data, err := readFilePrefix(ctx, f.files, file, maxMetadataBytes)
	if err != nil {
		return core.Metadata{}, err
	}
	processor, err := libraw.NewProcessor()
	if err != nil {
		return core.Metadata{}, fmt.Errorf("open LibRaw processor: %w", err)
	}
	defer processor.Close()
	if err := processor.OpenBuffer(data); err != nil {
		return core.Metadata{}, fmt.Errorf("read RAW metadata from %s: %w", file.Name, err)
	}
	values, err := processor.Metadata()
	if err != nil {
		return core.Metadata{}, fmt.Errorf("normalise RAW metadata from %s: %w", file.Name, err)
	}
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}

	metadata := core.Metadata{
		Camera:       normalizedCameraName(values.ID.NormalizedMake, values.ID.NormalizedModel, values.ID.Make, values.ID.Model),
		Lens:         strings.TrimSpace(values.Lens.Lens),
		FocalLength:  float64(values.Other.FocalLen),
		ExposureTime: float64(values.Other.Shutter),
		ISO:          int(values.Other.ISOSpeed),
		Aperture:     float64(values.Other.Aperture),
		Resolution: core.Resolution{
			Width:  int(values.Sizes.Width),
			Height: int(values.Sizes.Height),
		},
	}
	if values.Other.Timestamp > 0 {
		metadata.DateTaken = time.Unix(values.Other.Timestamp, 0).UTC()
	}
	return metadata, nil
}

func normalizedCameraName(normalizedMake, normalizedModel, rawMake, rawModel string) string {
	make := strings.TrimSpace(normalizedMake)
	if make == "" {
		make = strings.TrimSpace(rawMake)
	}
	model := strings.TrimSpace(normalizedModel)
	if model == "" {
		model = strings.TrimSpace(rawModel)
	}
	if make != "" && model != "" {
		return make + " " + model
	}
	return make + model
}
