// Package localfs implements the core FileSystem port using the local
// filesystem. It is the only place that reads browsed locations from the OS.
package localfs

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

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
		location := filepath.Join(folder, dirEntry.Name())
		infos = append(infos, core.FileInfo{
			Name:        dirEntry.Name(),
			Path:        location,
			IsFolder:    dirEntry.IsDir(),
			Size:        info.Size(),
			Created:     birthTime(location),
			Modified:    info.ModTime(),
			Owner:       owner(info),
			Permissions: info.Mode().String(),
		})
	}
	return infos, nil
}

// birthTime uses statx so a missing birth time is left blank rather than
// being replaced with the inode change time.
func birthTime(location string) time.Time {
	var stat unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, location, unix.AT_STATX_SYNC_AS_STAT, unix.STATX_BTIME, &stat); err != nil {
		return time.Time{}
	}
	if stat.Mask&unix.STATX_BTIME == 0 || stat.Btime.Sec <= 0 {
		return time.Time{}
	}
	return time.Unix(stat.Btime.Sec, int64(stat.Btime.Nsec)).UTC()
}

func owner(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	uid := strconv.FormatUint(uint64(stat.Uid), 10)
	if account, err := user.LookupId(uid); err == nil && account.Username != "" {
		return account.Username
	}
	return uid
}
