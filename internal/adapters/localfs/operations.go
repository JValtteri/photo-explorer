package localfs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errExists = errors.New("an Entry with that name already exists")

func childPath(folder, name string) (string, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", fmt.Errorf("invalid Entry name %q", name)
	}
	return filepath.Join(folder, name), nil
}

// Mkdir creates a local child Folder.
func (f *FileSystem) Mkdir(ctx context.Context, folder, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := childPath(folder, name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(target); err == nil {
		return errExists
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %q: %w", target, err)
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		return fmt.Errorf("create Folder %q: %w", target, err)
	}
	return nil
}

// Create creates a local empty File.
func (f *FileSystem) Create(ctx context.Context, folder, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := childPath(folder, name)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create File %q: %w", target, err)
	}
	return file.Close()
}

// Rename gives a local Entry a new Name in its current Folder.
func (f *FileSystem) Rename(ctx context.Context, p, newName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := childPath(filepath.Dir(p), newName)
	if err != nil {
		return err
	}
	if target != p {
		if _, err := os.Lstat(target); err == nil {
			return errExists
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat %q: %w", target, err)
		}
	}
	if err := os.Rename(p, target); err != nil {
		return fmt.Errorf("rename Entry %q: %w", p, err)
	}
	return nil
}
