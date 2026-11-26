// Package raw implements on-demand RAW development for the preview adapter.
// It exposes the same core.Previewer port as the embedded-preview adapter. In
// builds without cgo or with the ci build tag, development reports
// preview.ErrDevelopmentUnavailable so callers keep the embedded preview.
package raw

import (
	"context"
	"errors"
	"fmt"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// ErrNotRAW means the File's extension does not name a camera RAW Photo.
// Ordinary Photos keep their embedded or decoded preview.
var ErrNotRAW = errors.New("not a RAW Photo")

// Options are the LibRaw development settings required by the hybrid preview
// ADR. OutputColor follows LibRaw's colour-space constants; 1 is sRGB and 2 is
// Adobe RGB. UserFlip -1 means "use the orientation recorded in the RAW".
type Options struct {
	UseCameraWB     bool
	UseCameraMatrix bool
	OutputColor     int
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
		OutputColor:     1, // LIBRAW_COLORSPACE_sRGB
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

// Developer renders a true RAW development into an encoded JPEG preview. Its
// develop method is supplied by a build-tagged LibRaw or fallback adapter.
type Developer struct {
	options Options
}

// New creates a Developer with the default camera/sRGB/half-size options.
func New(options ...Option) *Developer {
	developer := &Developer{options: DefaultOptions()}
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
