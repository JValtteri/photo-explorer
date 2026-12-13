package metadata

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/evanoberholster/imagemeta"
	"github.com/evanoberholster/imagemeta/meta/exif"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// readEXIF runs the standard EXIF pass with imagemeta, reading the Photo by
// offset through the FileSystem port so only the metadata blocks are fetched.
// imagemeta reads only the primary EXIF: JPEG scanning stops at the first
// Start of Scan, and CR3 previews in mdat are not visited, so EXIF inside an
// embedded preview is ignored as ADR-0002 requires. No imagemeta type leaves
// this file.
func readEXIF(ctx context.Context, files core.FileSystem, file core.FileInfo) (metadata core.Metadata, err error) {
	if err := ctx.Err(); err != nil {
		return core.Metadata{}, err
	}
	if files == nil {
		return core.Metadata{}, fmt.Errorf("metadata FileSystem is not configured for %q", file.Path)
	}
	reader, err := files.OpenRandom(ctx, file.Path)
	if err != nil {
		return core.Metadata{}, fmt.Errorf("open Photo %q: %w", file.Path, err)
	}
	defer reader.Close()

	// A third-party parser over untrusted bytes must not take the app down.
	defer func() {
		if recovered := recover(); recovered != nil {
			metadata, err = core.Metadata{}, fmt.Errorf("parse EXIF in %q: %v", file.Path, recovered)
		}
	}()
	values, err := imagemeta.Decode(io.NewSectionReader(contextReaderAt{ctx: ctx, r: reader}, 0, reader.Size()))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return core.Metadata{}, ctxErr
	}
	if err != nil {
		return core.Metadata{}, fmt.Errorf("parse EXIF in %q: %w", file.Path, err)
	}
	return mapEXIF(values), nil
}

// contextReaderAt stops a decode promptly once the request is cancelled.
type contextReaderAt struct {
	ctx context.Context
	r   io.ReaderAt
}

func (c contextReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.ReadAt(p, off)
}

// mapEXIF converts imagemeta's EXIF into canonical Photo Metadata Fields.
func mapEXIF(values exif.Exif) core.Metadata {
	lens := strings.TrimSpace(values.ExifIFD.LensModel)
	if lens == "" {
		lens = strings.TrimSpace(values.ExifIFD.LensMake)
	}
	iso := values.ExifIFD.ISOSpeedRatings
	if iso == 0 {
		iso = values.ExifIFD.RecommendedExposureIndex
	}
	width, height := values.ExifIFD.PixelXDimension, values.ExifIFD.PixelYDimension
	if width == 0 {
		width = values.IFD0.ImageWidth
	}
	if height == 0 {
		height = values.IFD0.ImageHeight
	}
	taken := wallClockUTC(values.OriginalDate())
	if taken.IsZero() {
		taken = wallClockUTC(values.DigitizedDate())
	}
	return core.Metadata{
		DateTaken:    taken,
		Camera:       cameraName(values.IFD0.Make, values.IFD0.Model),
		Lens:         lens,
		FocalLength:  shortestFloat32(float32(values.ExifIFD.FocalLength)),
		ExposureTime: exposureSeconds(float32(values.ExifIFD.ExposureTime)),
		ISO:          int(iso),
		Aperture:     shortestFloat32(float32(values.ExifIFD.FNumber)),
		Resolution:   core.Resolution{Width: int(width), Height: int(height)},
	}
}

// wallClockUTC keeps the EXIF wall-clock value as canonical UTC with no
// offset applied and no subseconds. imagemeta attaches OffsetTime and
// SubSecTime; existing fixtures and display conventions use the bare wall
// clock, so those are dropped here.
func wallClockUTC(when time.Time) time.Time {
	if when.IsZero() {
		return time.Time{}
	}
	return time.Date(when.Year(), when.Month(), when.Day(), when.Hour(), when.Minute(), when.Second(), 0, time.UTC)
}

// shortestFloat32 widens a float32 through its shortest decimal form, so a
// stored 2.8 stays 2.8 rather than 2.799999952316284.
func shortestFloat32(value float32) float64 {
	if value <= 0 || math.IsInf(float64(value), 0) || math.IsNaN(float64(value)) {
		return 0
	}
	widened, err := strconv.ParseFloat(strconv.FormatFloat(float64(value), 'g', -1, 32), 64)
	if err != nil {
		return 0
	}
	return widened
}

// exposureSeconds restores a 1/N exposure that float32 cannot hold exactly,
// such as 1/13 s, when the float32 value is exactly 1/N rounded; other values
// go through shortestFloat32.
func exposureSeconds(value float32) float64 {
	if value > 0 && value < 1 {
		if n := math.Round(1 / float64(value)); float32(1/n) == value {
			return 1 / n
		}
	}
	return shortestFloat32(value)
}

// cameraName joins EXIF Make and Model without repeating a Make that the
// Model already starts with.
func cameraName(makeName, model string) string {
	makeName, model = strings.TrimSpace(makeName), strings.TrimSpace(model)
	if model == "" {
		return makeName
	}
	if makeName == "" || strings.HasPrefix(strings.ToLower(model), strings.ToLower(makeName)) {
		return model
	}
	return makeName + " " + model
}
