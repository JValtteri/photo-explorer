// Package localfs implements the core FileSystem port using the local
// filesystem. It is the only place that reads browsed locations from the OS.
package localfs

import (
	"context"
	"fmt"
	"io"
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
		infos = append(infos, describe(location, dirEntry.Name(), info))
	}
	return infos, nil
}

// Stat describes one local Entry. Created is blank when statx has no birth
// time; an inode change time is never reported as a creation time.
func (f *FileSystem) Stat(ctx context.Context, p string) (core.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return core.FileInfo{}, err
	}
	info, err := os.Stat(p)
	if err != nil {
		return core.FileInfo{}, fmt.Errorf("stat Entry %q: %w", p, err)
	}
	return describe(p, filepath.Base(p), info), nil
}

// Open returns a reader for one local Entry. The local adapter is the only
// place in the app that opens a browsed File on the operating system.
func (f *FileSystem) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("open Entry %q: %w", p, err)
	}
	return file, nil
}

// OpenRandom opens one local File for positioned reads. *os.File already
// provides ReadAt via pread, so only the size is captured at open time.
func (f *FileSystem) OpenRandom(ctx context.Context, p string) (core.RandomReader, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("open Entry %q: %w", p, err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("stat Entry %q: %w", p, err)
	}
	if info.IsDir() {
		file.Close()
		return nil, fmt.Errorf("open Entry %q: is a Folder", p)
	}
	return &localFile{File: file, size: info.Size()}, nil
}

type localFile struct {
	*os.File
	size int64
}

func (l *localFile) Size() int64 { return l.size }

func describe(location, name string, info os.FileInfo) core.FileInfo {
	return core.FileInfo{
		Name:        name,
		Path:        location,
		IsFolder:    info.IsDir(),
		IsSymlink:   info.Mode()&os.ModeSymlink != 0,
		Filesystem:  filesystem(info),
		Size:        info.Size(),
		Created:     birthTime(location),
		Modified:    info.ModTime(),
		Owner:       owner(info),
		Permissions: info.Mode().String(),
	}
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

// filesystem names the device an Entry lives on, so Folder size scans can
// stay on one filesystem.
func filesystem(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return strconv.FormatUint(uint64(stat.Dev), 10)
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
