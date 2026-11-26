//go:build !cgo || ci

package raw

import (
	"context"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// develop is the headless/portable build of the RAW developer. Callers see a
// non-modal development failure and keep the embedded preview or placeholder.
func (d *Developer) develop(_ context.Context, _ core.FileInfo, _ Options) (core.PreviewImage, error) {
	return core.PreviewImage{}, preview.ErrDevelopmentUnavailable
}
