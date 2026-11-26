package localfs

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var trashSeq atomic.Uint64

// trashDirectories names the two XDG trash directories used by a Trash
// operation: recoverable Entry data and its .trashinfo descriptions.
type trashDirectories struct {
	Files string
	Info  string
}

// TrashAvailable reports whether an Entry can be moved to the XDG home trash.
// The trash directories are created lazily; an unusable trash is reported as
// unavailable so core can warn before deleting permanently.
func (f *FileSystem) TrashAvailable(ctx context.Context, p string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !filepath.IsAbs(p) {
		return false, nil
	}
	dirs, err := trashDirs()
	if err != nil {
		return false, nil
	}
	probe, err := os.CreateTemp(dirs.Files, ".available-*")
	if err != nil {
		return false, nil
	}
	probe.Close()
	os.Remove(probe.Name())

	trashStat, err := os.Stat(dirs.Files)
	if err != nil {
		return false, nil
	}
	sourceStat, err := os.Stat(filepath.Dir(p))
	if err != nil {
		return false, nil
	}
	if trashStat.Sys().(*syscall.Stat_t).Dev != sourceStat.Sys().(*syscall.Stat_t).Dev {
		// The XDG home trash cannot rename across filesystems.
		return false, nil
	}
	if stat, err := os.Stat(dirs.Info); err != nil || !stat.IsDir() {
		return false, nil
	}
	return true, nil
}

// Trash moves Entries into the XDG home trash. The .trashinfo file is written
// before each move so a failed move leaves no unrecoverable Entry behind.
func (f *FileSystem) Trash(ctx context.Context, paths []string) error {
	dirs, err := trashDirs()
	if err != nil {
		return fmt.Errorf("XDG trash unavailable: %w", err)
	}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, infoPath, err := createTrashInfo(dirs.Info, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dirs.Files, name)
		if err := os.Rename(p, target); err != nil {
			os.Remove(infoPath)
			return fmt.Errorf("move Entry %q to trash: %w", p, err)
		}
	}
	return nil
}

// Delete permanently removes one Entry. Core calls it only after the user has
// confirmed the permanent-delete warning shown when XDG trash is unavailable.
func (f *FileSystem) Delete(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.RemoveAll(p); err != nil {
		return fmt.Errorf("delete Entry %q: %w", p, err)
	}
	return nil
}

func trashDirs() (trashDirectories, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return trashDirectories{}, err
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	trash := filepath.Join(dataHome, "Trash")
	dirs := trashDirectories{
		Files: filepath.Join(trash, "files"),
		Info:  filepath.Join(trash, "info"),
	}
	if err := os.MkdirAll(dirs.Files, 0o700); err != nil {
		return trashDirectories{}, err
	}
	if err := os.MkdirAll(dirs.Info, 0o700); err != nil {
		return trashDirectories{}, err
	}
	return dirs, nil
}

func createTrashInfo(infoDir, p string) (name, infoPath string, err error) {
	absolute, err := filepath.Abs(p)
	if err != nil {
		return "", "", fmt.Errorf("trash Entry %q: %w", p, err)
	}
	sequence := trashSeq.Add(1)
	for attempt := 0; attempt < 100; attempt++ {
		name = fmt.Sprintf("%s.%d.%d", filepath.Base(absolute), time.Now().UnixNano(), sequence+uint64(attempt))
		infoPath = filepath.Join(infoDir, name+".trashinfo")
		file, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", "", fmt.Errorf("create trash info for %q: %w", p, err)
		}
		content := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
			escapeTrashPath(absolute), time.Now().Format("2006-01-02T15:04:05"))
		if _, err := file.WriteString(content); err != nil {
			file.Close()
			os.Remove(infoPath)
			return "", "", fmt.Errorf("write trash info for %q: %w", p, err)
		}
		if err := file.Close(); err != nil {
			os.Remove(infoPath)
			return "", "", fmt.Errorf("write trash info for %q: %w", p, err)
		}
		return name, infoPath, nil
	}
	return "", "", fmt.Errorf("could not allocate a trash name for %q", p)
}

func escapeTrashPath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
