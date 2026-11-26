package core_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestExplorerDeletesSelectedEntriesToTrash(t *testing.T) {
	files := newTestFS("/photos",
		testFSEntry{name: "notes.txt", size: 12},
		testFSEntry{name: "roll", isFolder: true},
	)
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Delete(ctx, []string{"/photos/notes.txt", "/photos/roll"}, func(string, []string) bool {
		t.Fatal("confirmation must not be requested when XDG trash is available")
		return false
	})
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("Entries after Delete: %v, want empty detail list", entryNames(entries))
	}
	if got, want := files.trashed, []string{"/photos/notes.txt", "/photos/roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("trashed Entries: %v, want %v", got, want)
	}
	if len(files.permanentlyDeleted) != 0 {
		t.Errorf("permanently deleted Entries: %v, want none", files.permanentlyDeleted)
	}
}

func TestExplorerCanCancelPermanentDeleteWhenTrashIsUnavailable(t *testing.T) {
	files := newTestFS("/photos", testFSEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	var warning string
	confirmed := 0
	_, err := explorer.Delete(ctx, []string{"/photos/notes.txt"}, func(message string, paths []string) bool {
		confirmed++
		warning = message
		if !reflect.DeepEqual(paths, []string{"/photos/notes.txt"}) {
			t.Errorf("confirmation paths: %v", paths)
		}
		return false
	})
	if !errors.Is(err, core.ErrDeleteCancelled) {
		t.Fatalf("Delete when cancelled: got %v, want ErrDeleteCancelled", err)
	}
	if confirmed != 1 {
		t.Errorf("confirmation calls: got %d, want 1", confirmed)
	}
	if !strings.Contains(strings.ToLower(warning), "permanent") || !strings.Contains(strings.ToLower(warning), "trash") {
		t.Errorf("warning %q must state that trash is unavailable and deletion is permanent", warning)
	}
	if len(files.trashed) != 0 || len(files.permanentlyDeleted) != 0 {
		t.Errorf("cancelled Delete changed the filesystem: trashed=%v deleted=%v", files.trashed, files.permanentlyDeleted)
	}
	if got := entryNames(explorer.Entries()); !reflect.DeepEqual(got, []string{"notes.txt"}) {
		t.Errorf("Entries after cancelled Delete: %v", got)
	}
}

func TestExplorerDeletesMixedSelectionByTrashability(t *testing.T) {
	files := newTestFS("/photos",
		testFSEntry{name: "trashable.jpg", size: 12},
		testFSEntry{name: "permanent.txt", size: 12},
	)
	files.trashByPath = map[string]bool{
		"/photos/trashable.jpg": true,
		"/photos/permanent.txt": false,
	}
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	confirmed := 0
	entries, err := explorer.Delete(ctx, []string{"/photos/trashable.jpg", "/photos/permanent.txt"},
		func(warning string, paths []string) bool {
			confirmed++
			if warning != core.PermanentDeleteWarning {
				t.Errorf("warning: got %q, want %q", warning, core.PermanentDeleteWarning)
			}
			if want := []string{"/photos/permanent.txt"}; !reflect.DeepEqual(paths, want) {
				t.Errorf("confirmation paths: got %v, want only non-trashable %v", paths, want)
			}
			return true
		})
	if err != nil {
		t.Fatalf("Delete mixed selection: %v", err)
	}
	if confirmed != 1 {
		t.Errorf("confirmation calls: got %d, want 1", confirmed)
	}
	if got, want := files.trashed, []string{"/photos/trashable.jpg"}; !reflect.DeepEqual(got, want) {
		t.Errorf("trashed Entries: got %v, want %v", got, want)
	}
	if got, want := files.permanentlyDeleted, []string{"/photos/permanent.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("permanently deleted Entries: got %v, want %v", got, want)
	}
	if len(entries) != 0 {
		t.Fatalf("Entries after mixed Delete: %v", entryNames(entries))
	}
}

func TestExplorerMixedDeleteCancellationChangesNothing(t *testing.T) {
	files := newTestFS("/photos",
		testFSEntry{name: "trashable.jpg", size: 12},
		testFSEntry{name: "permanent.txt", size: 12},
	)
	files.trashByPath = map[string]bool{
		"/photos/trashable.jpg": true,
		"/photos/permanent.txt": false,
	}
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	if _, err := explorer.Delete(ctx, []string{"/photos/trashable.jpg", "/photos/permanent.txt"},
		func(string, []string) bool { return false }); !errors.Is(err, core.ErrDeleteCancelled) {
		t.Fatalf("cancelled mixed Delete: got %v, want ErrDeleteCancelled", err)
	}
	if len(files.trashed) != 0 || len(files.permanentlyDeleted) != 0 {
		t.Errorf("cancelled mixed Delete changed the filesystem: trashed=%v deleted=%v",
			files.trashed, files.permanentlyDeleted)
	}
	if got := entryNames(explorer.Entries()); !reflect.DeepEqual(got, []string{"permanent.txt", "trashable.jpg"}) {
		t.Errorf("Entries after cancelled mixed Delete: %v", got)
	}
}

func TestExplorerDeletesPermanentlyOnlyAfterWarningIsConfirmed(t *testing.T) {
	files := newTestFS("/photos", testFSEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Delete(ctx, []string{"/photos/notes.txt"}, func(message string, _ []string) bool {
		if message != core.PermanentDeleteWarning {
			t.Errorf("warning: got %q, want %q", message, core.PermanentDeleteWarning)
		}
		return true
	})
	if err != nil {
		t.Fatalf("confirmed Delete: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("Entries after confirmed Delete: %v, want empty", entryNames(entries))
	}
	if got, want := files.permanentlyDeleted, []string{"/photos/notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("permanently deleted Entries: %v, want %v", got, want)
	}
	if len(files.trashed) != 0 {
		t.Errorf("trashed Entries: %v, want none when trash is unavailable", files.trashed)
	}
}

func TestExplorerDoesNotDeleteWithoutConfirmationCallback(t *testing.T) {
	files := newTestFS("/photos", testFSEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	if _, err := explorer.Delete(ctx, []string{"/photos/notes.txt"}, nil); !errors.Is(err, core.ErrDeleteCancelled) {
		t.Fatalf("Delete without confirmation: got %v, want ErrDeleteCancelled", err)
	}
	if len(files.permanentlyDeleted) != 0 || len(files.trashed) != 0 {
		t.Errorf("Delete without confirmation changed the filesystem: deleted=%v trashed=%v", files.permanentlyDeleted, files.trashed)
	}
}

func TestExplorerCopiesAndMovesSelectedEntriesIntoDestinationFolder(t *testing.T) {
	files := newTestFS("/photos",
		testFSEntry{name: "notes.txt", size: 12},
		testFSEntry{name: "extra.txt", size: 3},
		testFSEntry{name: "roll", isFolder: true},
	)
	files.add("/photos/roll", "inside.jpg", false, 100)
	files.add("/archive", "old.txt", false, 8)
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Copy(ctx, []string{"/photos/notes.txt", "/photos/roll"}, "/archive")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if got, want := entryNames(entries), []string{"roll", "extra.txt", "notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after Copy: %v, want %v", got, want)
	}
	archive, err := files.List(ctx, "/archive")
	if err != nil {
		t.Fatalf("List destination: %v", err)
	}
	if got, want := infoNames(archive), []string{"notes.txt", "old.txt", "roll"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("destination after Copy: %v, want %v", got, want)
	}
	copiedChildren, err := files.List(ctx, "/archive/roll")
	if err != nil {
		t.Fatalf("List copied Folder: %v", err)
	}
	if len(copiedChildren) != 1 || copiedChildren[0].Name != "inside.jpg" {
		t.Fatalf("copied Folder children: %#v", copiedChildren)
	}

	entries, err = explorer.Move(ctx, []string{"/photos/extra.txt"}, "/archive")
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if got, want := entryNames(entries), []string{"roll", "notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after Move: %v, want %v", got, want)
	}
	archive, err = files.List(ctx, "/archive")
	if err != nil {
		t.Fatalf("List destination after Move: %v", err)
	}
	if got, want := infoNames(archive), []string{"extra.txt", "notes.txt", "old.txt", "roll"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("destination after Move: %v, want %v", got, want)
	}
}

func TestExplorerRenamesEntryAndRefreshesDetailList(t *testing.T) {
	files := newTestFS("/photos",
		testFSEntry{name: "notes.txt", size: 12},
		testFSEntry{name: "holiday", isFolder: true},
	)
	files.add("/photos/holiday", "inside.jpg", false, 100)
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Rename(ctx, "/photos/notes.txt", "photo-notes.txt")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if got, want := entryNames(entries), []string{"holiday", "photo-notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after Rename: %v, want %v", got, want)
	}

	entries, err = explorer.Rename(ctx, "/photos/holiday", "trip")
	if err != nil {
		t.Fatalf("Rename Folder: %v", err)
	}
	if got, want := entryNames(entries), []string{"trip", "photo-notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after renaming Folder: %v, want %v", got, want)
	}
	children, err := files.List(ctx, "/photos/trip")
	if err != nil {
		t.Fatalf("List renamed Folder: %v", err)
	}
	if len(children) != 1 || children[0].Name != "inside.jpg" {
		t.Fatalf("children of renamed Folder: %#v", children)
	}

	if _, err := explorer.Rename(ctx, "/photos/trip", "../escape"); !errors.Is(err, core.ErrInvalidName) {
		t.Errorf("Rename with invalid name: got %v, want ErrInvalidName", err)
	}
	if got := entryNames(explorer.Entries()); !reflect.DeepEqual(got, []string{"trip", "photo-notes.txt"}) {
		t.Errorf("Entries after rejected Rename: %v", got)
	}
}

func TestExplorerCreatesFolderAndFileInCurrentFolderAndRefreshesDetailList(t *testing.T) {
	files := newTestFS("/photos", testFSEntry{name: "notes.txt", size: 12})
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.CreateFolder(ctx, "holiday")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if got, want := entryNames(entries), []string{"holiday", "notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after CreateFolder: %v, want %v", got, want)
	}

	entries, err = explorer.CreateFile(ctx, "readme.md")
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	if got, want := entryNames(entries), []string{"holiday", "notes.txt", "readme.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries after CreateFile: %v, want %v", got, want)
	}

	stored, err := files.List(ctx, "/photos")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	byName := make(map[string]core.FileInfo, len(stored))
	for _, info := range stored {
		byName[info.Name] = info
	}
	if folder, ok := byName["holiday"]; !ok || !folder.IsFolder {
		t.Errorf("created Folder holiday: %#v", folder)
	}
	if file, ok := byName["readme.md"]; !ok || file.IsFolder || file.Size != 0 {
		t.Errorf("created empty File readme.md: %#v", file)
	}
	if got := explorer.Entries(); !reflect.DeepEqual(entryNames(got), []string{"holiday", "notes.txt", "readme.md"}) {
		t.Errorf("Entries after operations: %v", entryNames(got))
	}
}
