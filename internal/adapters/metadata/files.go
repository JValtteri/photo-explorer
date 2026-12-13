package metadata

import (
	"context"
	"fmt"
	"io"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// maxMetadataBytes bounds how much of a RAW Photo the LibRaw fallback reads.
const maxMetadataBytes = 8 << 20

// readFilePrefix reads at most limit bytes through the FileSystem port. The
// metadata adapter never opens a browsed file directly; the local adapter owns
// all operating-system access.
func readFilePrefix(ctx context.Context, files core.FileSystem, file core.FileInfo, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if files == nil {
		return nil, fmt.Errorf("metadata FileSystem is not configured for %q", file.Path)
	}
	reader, err := files.Open(ctx, file.Path)
	if err != nil {
		return nil, fmt.Errorf("open Photo %q: %w", file.Path, err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("read Photo %q: %w", file.Path, err)
	}
	return data, nil
}
