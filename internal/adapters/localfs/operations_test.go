package localfs_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
)

func TestLocalFileSystemOrganisesEntries(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	photos := filepath.Join(root, "photos")
	archive := filepath.Join(root, "archive")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	fs := localfs.New()

	if err := fs.Mkdir(ctx, photos, "roll"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := fs.Create(ctx, filepath.Join(photos, "roll"), "inside.txt"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := fs.Create(ctx, photos, "notes.txt"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := fs.Rename(ctx, filepath.Join(photos, "notes.txt"), "renamed.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := fs.Copy(ctx, []string{filepath.Join(photos, "roll")}, archive); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if err := fs.Move(ctx, []string{filepath.Join(photos, "renamed.txt")}, archive); err != nil {
		t.Fatalf("Move: %v", err)
	}

	for _, name := range []string{
		filepath.Join(archive, "roll", "inside.txt"),
		filepath.Join(archive, "renamed.txt"),
	} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("expected %q to exist: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(photos, "renamed.txt")); !os.IsNotExist(err) {
		t.Errorf("moved File still in source Folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(photos, "roll", "inside.txt")); err != nil {
		t.Errorf("copied source Folder changed: %v", err)
	}
	if err := fs.Create(ctx, photos, "notes.txt"); err != nil {
		t.Fatalf("Create after Move: %v", err)
	}
	if err := fs.Create(ctx, photos, "notes.txt"); err == nil {
		t.Error("Create over an existing Entry succeeded")
	}
}

func TestLocalFileSystemTrashesEntryWithInfoFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg-data"))
	photos := filepath.Join(root, "photos")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(photos, "holiday photo.txt")
	if err := os.WriteFile(entry, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	fs := localfs.New()
	available, err := fs.TrashAvailable(ctx, entry)
	if err != nil {
		t.Fatalf("TrashAvailable: %v", err)
	}
	if !available {
		t.Fatal("XDG home trash reported unavailable on the same filesystem")
	}
	if err := fs.Trash(ctx, []string{entry}); err != nil {
		t.Fatalf("Trash: %v", err)
	}
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Errorf("trashed Entry still exists: %v", err)
	}

	infoDir := filepath.Join(root, "xdg-data", "Trash", "info")
	files, err := os.ReadDir(infoDir)
	if err != nil {
		t.Fatalf("read trash info: %v", err)
	}
	var info string
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".trashinfo") {
			content, err := os.ReadFile(filepath.Join(infoDir, file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			info = string(content)
		}
	}
	wantPath := strings.ReplaceAll(filepath.ToSlash(entry), " ", "%20")
	if !strings.Contains(info, "[Trash Info]") || !strings.Contains(info, "Path="+wantPath) {
		t.Errorf("trash info = %q, want Path=%s", info, wantPath)
	}
	if !strings.Contains(info, "DeletionDate=") {
		t.Errorf("trash info has no DeletionDate: %q", info)
	}
}

func TestLocalFileSystemDeletesPermanentlyWhenAsked(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	entry := filepath.Join(root, "temporary.txt")
	if err := os.WriteFile(entry, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := localfs.New().Delete(ctx, entry); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Errorf("permanently deleted Entry still exists: %v", err)
	}
}
