// Package metadata implements the core.MetadataReader port with a pure-Go
// standard EXIF pass (imagemeta, reading by offset) and a normalised fallback. In a cgo build with LibRaw the
// fallback is LibRaw; in a ci or non-cgo build it reports that LibRaw is
// unavailable. All file reads go through the core.FileSystem port.
package metadata

import (
	"context"
	"errors"
	"fmt"

	"github.com/evanoberholster/imagemeta"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Reader reads Photo Metadata Fields from standard EXIF first and fills only
// missing fields from the normalised fallback, as required by the metadata
// precedence decision. It reads all bytes through the FileSystem port.
type Reader struct {
	files    core.FileSystem
	fallback core.MetadataReader
}

// Option configures a Reader.
type Option func(*Reader)

// WithRawFallback supplies a normalised metadata reader used only for fields
// that standard EXIF does not provide. Tests inject a fake to verify
// precedence without native libraries.
func WithRawFallback(fallback core.MetadataReader) Option {
	return func(r *Reader) { r.fallback = fallback }
}

// New creates a metadata Reader. LibRaw is the normalised fallback in a cgo
// build; a ci or non-cgo build reports ErrLibRawUnavailable rather than
// pretending to decode RAW metadata.
func New(files core.FileSystem, options ...Option) *Reader {
	reader := &Reader{files: files, fallback: defaultMetadataFallback(files)}
	for _, option := range options {
		option(reader)
	}
	return reader
}

var _ core.MetadataReader = (*Reader)(nil)

// Read returns canonical Photo Metadata Fields. Common Entry fields come from
// core.FileInfo and are deliberately not repeated here. A Photo without any
// Photo metadata, EXIF-less PNGs and JPEGs included, returns an error
// wrapping core.ErrNoPhotoMetadata; an unsupported or corrupt input returns
// another error. Fields are blank in both cases.
func (r *Reader) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	if !core.IsPhotoName(file.Name) {
		return core.Metadata{}, fmt.Errorf("unsupported Photo type %q", file.Name)
	}
	exif, exifErr := readEXIF(ctx, r.files, file)
	if exifErr != nil {
		if err := ctx.Err(); err != nil {
			return core.Metadata{}, err
		}
		exif = core.Metadata{}
	}
	if exifErr == nil && hasAllPhotoFields(exif) {
		// The fallback could only fill blank fields; skip its RAW decode.
		return exif, nil
	}
	fallback, fallbackErr := core.Metadata{}, error(nil)
	if r.fallback != nil {
		fallback, fallbackErr = r.fallback.Read(ctx, file)
	}
	if exifErr != nil {
		if fallbackErr == nil && fallback.HasPhotoValues() {
			return fallback, nil
		}
		if noEXIF(exifErr) && fallbackNotApplicable(file, fallbackErr) {
			return core.Metadata{}, fmt.Errorf("%s: %w", file.Name, core.ErrNoPhotoMetadata)
		}
		if fallbackErr != nil {
			return core.Metadata{}, fmt.Errorf("read metadata from %s: %w", file.Name, errors.Join(exifErr, fallbackErr))
		}
		return core.Metadata{}, fmt.Errorf("read metadata from %s: %w", file.Name, exifErr)
	}
	merged := fillMissing(exif, fallback)
	if !merged.HasPhotoValues() {
		return core.Metadata{}, fmt.Errorf("%s: %w", file.Name, core.ErrNoPhotoMetadata)
	}
	return merged, nil
}

// noEXIF reports whether the EXIF pass found a readable file without EXIF,
// as a PNG screenshot is, rather than one it could not parse.
func noEXIF(err error) bool {
	return errors.Is(err, imagemeta.ErrNoExif)
}

// fallbackNotApplicable reports whether the normalised fallback had nothing
// to say about file: it read no values, does not handle the type, or is a
// LibRaw that is missing but would not have applied to a non-RAW Photo.
func fallbackNotApplicable(file core.FileInfo, err error) bool {
	return err == nil || errors.Is(err, ErrNotRAW) ||
		(errors.Is(err, ErrLibRawUnavailable) && !core.IsRawName(file.Name))
}

// hasAllPhotoFields reports whether every field the fallback could fill is
// already set.
func hasAllPhotoFields(m core.Metadata) bool {
	return !m.DateTaken.IsZero() && m.Camera != "" && m.Lens != "" && m.FocalLength != 0 &&
		m.ExposureTime != 0 && m.ISO != 0 && m.Aperture != 0 && m.Resolution.Width != 0 && m.Resolution.Height != 0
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
