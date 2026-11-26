package core_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestDropOutsideAppIsRejectedWithoutChangingEntries(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "roll", isFolder: true},
	)
	explorer := core.NewExplorer(files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	_, err := explorer.Drop(ctx, core.DropIntent{SourcePaths: []string{"/photos/notes.txt"}})
	if !errors.Is(err, core.ErrDragOutUnsupported) {
		t.Fatalf("Drop outside app: got %v, want ErrDragOutUnsupported", err)
	}
	if got, want := entryNames(explorer.Entries()), []string{"roll", "notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Entries after rejected Drop: %v, want %v", got, want)
	}
	source, err := files.List(ctx, "/photos")
	if err != nil {
		t.Fatalf("List source Folder: %v", err)
	}
	if got, want := infoNames(source), []string{"notes.txt", "roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("source Folder after rejected Drop: %v, want %v", got, want)
	}
	if len(files.trashed) != 0 || len(files.permanentlyDeleted) != 0 {
		t.Errorf("rejected Drop deleted Entries: trashed=%v deleted=%v", files.trashed, files.permanentlyDeleted)
	}
}

func TestExternalDropOnFolderCopiesFilesIntoApp(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "roll", isFolder: true},
	)
	files.add("/desktop", "new.jpg", false, 4096)
	explorer := core.NewExplorer(files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Drop(ctx, core.DropIntent{
		SourcePaths: []string{"/desktop/new.jpg"},
		Destination: "/photos/roll",
		External:    true,
	})
	if err != nil {
		t.Fatalf("external Drop: %v", err)
	}
	if got, want := entryNames(entries), []string{"roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Entries after external Drop: %v, want %v", got, want)
	}
	source, err := files.List(ctx, "/desktop")
	if err != nil {
		t.Fatalf("List external source Folder: %v", err)
	}
	if got, want := infoNames(source), []string{"new.jpg"}; !reflect.DeepEqual(got, want) {
		t.Errorf("external source Folder after Drop: %v, want %v", got, want)
	}
	destination, err := files.List(ctx, "/photos/roll")
	if err != nil {
		t.Fatalf("List destination Folder: %v", err)
	}
	if got, want := infoNames(destination), []string{"new.jpg"}; !reflect.DeepEqual(got, want) {
		t.Errorf("destination Folder after external Drop: %v, want %v", got, want)
	}
}

func TestCtrlDropOnFolderCopiesEntryInsteadOfMovingIt(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "roll", isFolder: true},
	)
	explorer := core.NewExplorer(files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Drop(ctx, core.DropIntent{
		SourcePaths: []string{"/photos/notes.txt"},
		Destination: "/photos/roll",
		Copy:        true,
	})
	if err != nil {
		t.Fatalf("Ctrl Drop: %v", err)
	}
	if got, want := entryNames(entries), []string{"roll", "notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Entries after Ctrl Drop: %v, want %v", got, want)
	}
	source, err := files.List(ctx, "/photos")
	if err != nil {
		t.Fatalf("List source Folder: %v", err)
	}
	if got, want := infoNames(source), []string{"notes.txt", "roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("source Folder after Ctrl Drop: %v, want %v", got, want)
	}
	destination, err := files.List(ctx, "/photos/roll")
	if err != nil {
		t.Fatalf("List destination Folder: %v", err)
	}
	if got, want := infoNames(destination), []string{"notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("destination Folder after Ctrl Drop: %v, want %v", got, want)
	}
}

func TestDropOnFolderMovesEntryIntoThatFolder(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "roll", isFolder: true},
	)
	explorer := core.NewExplorer(files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	entries, err := explorer.Drop(ctx, core.DropIntent{
		SourcePaths: []string{"/photos/notes.txt"},
		Destination: "/photos/roll",
	})
	if err != nil {
		t.Fatalf("Drop: %v", err)
	}
	if got, want := entryNames(entries), []string{"roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Entries after Drop: %v, want %v", got, want)
	}
	source, err := files.List(ctx, "/photos")
	if err != nil {
		t.Fatalf("List source Folder: %v", err)
	}
	if got, want := infoNames(source), []string{"roll"}; !reflect.DeepEqual(got, want) {
		t.Errorf("source Folder after Drop: %v, want %v", got, want)
	}
	destination, err := files.List(ctx, "/photos/roll")
	if err != nil {
		t.Fatalf("List destination Folder: %v", err)
	}
	if got, want := infoNames(destination), []string{"notes.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("destination Folder after Drop: %v, want %v", got, want)
	}
}
