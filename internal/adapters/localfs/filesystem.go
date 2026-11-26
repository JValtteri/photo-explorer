// Package localfs implements the core FileSystem port using the local
// filesystem. It is the only place that reads browsed locations from the OS.
package localfs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// FileSystem is the local adapter for core.FileSystem.
type FileSystem struct{}

var _ core.FileSystem = (*FileSystem)(nil)

// New creates a local FileSystem adapter.
func New() *FileSystem {
	return &FileSystem{}
}

// List reads the direct Entries of a local Folder.
func (f *FileSystem) List(ctx context.Context, folder string) ([]core.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("list folder %q: %w", folder, err)
	}
	infos := make([]core.FileInfo, 0, len(dirEntries))
	for _, dirEntry := range dirEntries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := dirEntry.Info()
		if err != nil {
			return nil, fmt.Errorf("stat entry %q: %w", dirEntry.Name(), err)
		}
		infos = append(infos, core.FileInfo{
			Name:     dirEntry.Name(),
			Path:     filepath.Join(folder, dirEntry.Name()),
			IsFolder: dirEntry.IsDir(),
			Size:     info.Size(),
		})
	}
	return infos, nil
}
