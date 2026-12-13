// Package raw implements on-demand RAW development for the preview adapter.
// It exposes the same core.Previewer port as the embedded-preview adapter. In
// builds without cgo or with the ci build tag, development reports
// preview.ErrDevelopmentUnavailable so callers keep the embedded preview.
package raw

import (
	"context"
	"errors"
	"fmt"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// maxRawBytes bounds the bytes handed to LibRaw for one Photo.
const maxRawBytes = 128 << 20

// ColorSpace is the LibRaw output colour space. The values match LibRaw's
// LIBRAW_COLORSPACE constants so no unnamed integer is passed to the decoder.
type ColorSpace int

const (
	// ColorSpaceUnspecified leaves LibRaw's own default in place.
	ColorSpaceUnspecified ColorSpace = 0
	// ColorSpaceSRGB is LIBRAW_COLORSPACE_sRGB.
	ColorSpaceSRGB ColorSpace = 1
	// ColorSpaceAdobeRGB is LIBRAW_COLORSPACE_AdobeRGB.
	ColorSpaceAdobeRGB ColorSpace = 2
)

// ErrNotRAW means the File's extension does not name a camera RAW Photo.
// Ordinary Photos keep their embedded or decoded preview.
var ErrNotRAW = errors.New("not a RAW Photo")

// Options are the LibRaw development settings required by the hybrid preview
// ADR. OutputColor is a named ColorSpace rather than a bare LibRaw integer.
// UserFlip -1 means "use the orientation recorded in the RAW".
type Options struct {
	UseCameraWB     bool
	UseCameraMatrix bool
	OutputColor     ColorSpace
	HalfSize        bool
	UserFlip        int
}

// DefaultOptions returns the fast, colour-managed development settings:
// camera white balance, camera colour matrix, sRGB, camera orientation and
// half-size processing.
func DefaultOptions() Options {
	return Options{
		UseCameraWB:     true,
		UseCameraMatrix: true,
		OutputColor:     ColorSpaceSRGB,
		HalfSize:        true,
		UserFlip:        -1,
	}
}

// Option configures a Developer.
type Option func(*Developer)

// WithOptions replaces the default development options. It is primarily used
// by adapter tests to prove each option reaches the renderer.
func WithOptions(options Options) Option {
	return func(d *Developer) { d.options = options }
}

// WithMaxEdge overrides preview.DefaultMaxEdge, the longest edge in pixels of
// the encoded development. Smaller developments are never upscaled.
func WithMaxEdge(pixels int) Option {
	return func(d *Developer) { d.maxEdge = pixels }
}

// Developer renders a true RAW development into an encoded JPEG preview,
// downscaled to maxEdge before encoding so the preview adapter caches it as
// is. Its
// develop method is supplied by a build-tagged LibRaw or fallback adapter, and
// every file read goes through the injected FileSystem port.
type Developer struct {
	files   core.FileSystem
	options Options
	maxEdge int
}

// New creates a Developer with the default camera/sRGB/half-size options.
func New(files core.FileSystem, options ...Option) *Developer {
	developer := &Developer{files: files, options: DefaultOptions(), maxEdge: preview.DefaultMaxEdge}
	for _, option := range options {
		option(developer)
	}
	return developer
}

// Options returns the development settings this Developer applies.
func (d *Developer) Options() Options {
	return d.options
}

var _ core.Previewer = (*Developer)(nil)

// Render develops one RAW Photo. Ordinary image extensions are rejected so a
// JPEG, PNG, WebP or GIF always keeps its normal preview.
func (d *Developer) Render(ctx context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	if err := ctx.Err(); err != nil {
		return core.PreviewImage{}, err
	}
	if request.RequestedMode() != core.PreviewDeveloped {
		return core.PreviewImage{}, fmt.Errorf("RAW developer requires a developed preview request")
	}
	if !core.IsRawName(request.File.Name) {
		return core.PreviewImage{}, fmt.Errorf("%w: %s", ErrNotRAW, request.File.Name)
	}
	image, err := d.develop(ctx, request.File, d.options)
	if err != nil {
		return core.PreviewImage{}, fmt.Errorf("develop RAW Photo %s: %w", request.File.Name, err)
	}
	image.Mode = core.PreviewDeveloped
	return image, nil
}

// readRawBytes reads the RAW Photo through the FileSystem port before handing
// it to LibRaw as an in-memory buffer. LibRaw needs the whole File, so the
// random-access open only saves buffer growth by sizing the read up front.
func readRawBytes(ctx context.Context, files core.FileSystem, file core.FileInfo) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if files == nil {
		return nil, fmt.Errorf("RAW FileSystem is not configured for %q", file.Path)
	}
	reader, err := files.OpenRandom(ctx, file.Path)
	if err != nil {
		return nil, fmt.Errorf("open RAW Photo %q: %w", file.Path, err)
	}
	defer reader.Close()
	data, err := core.ReadUpTo(reader, maxRawBytes)
	if err != nil {
		return nil, fmt.Errorf("read RAW Photo %q: %w", file.Path, err)
	}
	return data, nil
}
