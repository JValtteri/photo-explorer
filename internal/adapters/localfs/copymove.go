package localfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func crossDevice(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

// Copy duplicates Entries into a destination Folder. A source Folder is
// copied recursively. Existing destination Entries are never overwritten.
func (f *FileSystem) Copy(ctx context.Context, paths []string, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targets, err := copyTargets(paths, destination)
	if err != nil {
		return err
	}
	for i, source := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := copyEntry(ctx, source, targets[i]); err != nil {
			return err
		}
	}
	return nil
}

// Move relocates Entries into a destination Folder. Same-filesystem moves use
// rename; a move across filesystems copies first and removes the source only
// once the copy has completed. Existing destination Entries are not
// overwritten.
func (f *FileSystem) Move(ctx context.Context, paths []string, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targets, err := copyTargets(paths, destination)
	if err != nil {
		return err
	}
	for i, source := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := targets[i]
		if err := os.Rename(source, target); err == nil {
			continue
		} else if !crossDevice(err) {
			return fmt.Errorf("move Entry %q: %w", source, err)
		}
		if err := copyEntry(ctx, source, target); err != nil {
			return err
		}
		if err := os.RemoveAll(source); err != nil {
			return fmt.Errorf("finish move of %q: %w", source, err)
		}
	}
	return nil
}

func copyTargets(paths []string, destination string) ([]string, error) {
	targets := make([]string, 0, len(paths))
	for _, source := range paths {
		target := filepath.Join(destination, filepath.Base(source))
		if source == target {
			return nil, fmt.Errorf("cannot move Entry %q into itself", source)
		}
		if relative, err := filepath.Rel(source, destination); err == nil &&
			relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("cannot copy Entry %q into itself", source)
		}
		if _, err := os.Lstat(target); err == nil {
			return nil, errExists
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("stat %q: %w", target, err)
		}
		targets = append(targets, target)
	}
	return targets, nil
}

func copyEntry(ctx context.Context, source, target string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("stat Entry %q: %w", source, err)
	}
	if info.IsDir() {
		if err := os.Mkdir(target, info.Mode().Perm()); err != nil {
			return fmt.Errorf("create Folder %q: %w", target, err)
		}
		children, err := os.ReadDir(source)
		if err != nil {
			return fmt.Errorf("list Folder %q: %w", source, err)
		}
		for _, child := range children {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := copyEntry(ctx, filepath.Join(source, child.Name()), filepath.Join(target, child.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cannot copy special Entry %q", source)
	}
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open Entry %q: %w", source, err)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create copy %q: %w", target, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("copy Entry %q: %w", source, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("finish copy %q: %w", target, err)
	}
	return nil
}
