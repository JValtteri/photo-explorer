// Package metadata implements the core.MetadataReader port with a pure-Go
// standard EXIF pass and an injectable normalised fallback. It replaces no
// LibRaw functionality: the default fallback is a small pure-Go TIFF subset.
// A LibRaw-normalised reader can be supplied with WithRawFallback when a
// native LibRaw build is available.
package metadata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// maxMetadataBytes bounds how much of a Photo is examined. EXIF and RAW
// identification data live at the start of the supported formats.
const maxMetadataBytes = 8 << 20

// Reader reads Photo Metadata Fields from standard EXIF first and fills only
// missing fields from the normalised fallback.
type Reader struct {
	fallback core.MetadataReader
}

// Option configures a Reader.
type Option func(*Reader)

// WithRawFallback supplies a normalised metadata reader used only for fields
// that standard EXIF does not provide. A LibRaw adapter implements this seam;
// tests inject a fake to verify precedence without native libraries.
func WithRawFallback(fallback core.MetadataReader) Option {
	return func(r *Reader) { r.fallback = fallback }
}

// New creates a metadata Reader. By default the fallback reads a small
// standard-TIFF subset in pure Go; it is not LibRaw.
func New(options ...Option) *Reader {
	reader := &Reader{fallback: TIFFFallback{}}
	for _, option := range options {
		option(reader)
	}
	return reader
}

var _ core.MetadataReader = (*Reader)(nil)

// Read returns canonical Photo Metadata Fields. Common Entry fields come from
// core.FileInfo and are deliberately not repeated here. An unsupported,
// corrupt or metadata-free input returns an error and blank fields; the core
// turns that into a non-modal status message.
func (r *Reader) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	if !core.IsPhotoName(file.Name) {
		return core.Metadata{}, fmt.Errorf("unsupported Photo type %q", file.Name)
	}
	data, err := readPrefix(file.Path)
	if err != nil {
		return core.Metadata{}, err
	}
	exif, exifErr := parseEXIF(data)
	if exifErr != nil {
		exif = core.Metadata{}
	}
	fallback, fallbackErr := core.Metadata{}, error(nil)
	if r.fallback != nil {
		fallback, fallbackErr = r.fallback.Read(ctx, file)
	}
	if exifErr != nil {
		if fallbackErr == nil && fallback.HasPhotoValues() {
			return fallback, nil
		}
		return core.Metadata{}, fmt.Errorf("read metadata from %s: %w", file.Name, exifErr)
	}
	merged := fillMissing(exif, fallback)
	if !merged.HasPhotoValues() {
		return core.Metadata{}, errors.New("no Photo metadata found")
	}
	return merged, nil
}

// fillMissing applies per-field precedence: EXIF values win, and the
// normalised fallback supplies only fields EXIF did not provide.
func fillMissing(exif, fallback core.Metadata) core.Metadata {
	if exif.DateTaken.IsZero() {
		exif.DateTaken = fallback.DateTaken
	}
	if exif.Camera == "" {
		exif.Camera = fallback.Camera
	}
	if exif.Lens == "" {
		exif.Lens = fallback.Lens
	}
	if exif.FocalLength == 0 {
		exif.FocalLength = fallback.FocalLength
	}
	if exif.ExposureTime == 0 {
		exif.ExposureTime = fallback.ExposureTime
	}
	if exif.ISO == 0 {
		exif.ISO = fallback.ISO
	}
	if exif.Aperture == 0 {
		exif.Aperture = fallback.Aperture
	}
	if exif.Resolution == (core.Resolution{}) {
		exif.Resolution = fallback.Resolution
	}
	return exif
}

func readPrefix(location string) ([]byte, error) {
	file, err := os.Open(location)
	if err != nil {
		return nil, fmt.Errorf("open Photo %q: %w", location, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxMetadataBytes))
	if err != nil {
		return nil, fmt.Errorf("read Photo %q: %w", location, err)
	}
	return data, nil
}
