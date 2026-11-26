package core_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type fakeFileSystem struct {
	infos []core.FileInfo
	err   error
}

func (f fakeFileSystem) List(context.Context, string) ([]core.FileInfo, error) {
	return append([]core.FileInfo(nil), f.infos...), f.err
}

func (f fakeFileSystem) Mkdir(context.Context, string, string) error {
	return errors.New("unexpected Mkdir")
}
func (f fakeFileSystem) Create(context.Context, string, string) error {
	return errors.New("unexpected Create")
}
func (f fakeFileSystem) Rename(context.Context, string, string) error {
	return errors.New("unexpected Rename")
}
func (f fakeFileSystem) Copy(context.Context, []string, string) error {
	return errors.New("unexpected Copy")
}
func (f fakeFileSystem) Move(context.Context, []string, string) error {
	return errors.New("unexpected Move")
}
func (f fakeFileSystem) TrashAvailable(context.Context, string) (bool, error) {
	return false, errors.New("unexpected TrashAvailable")
}
func (f fakeFileSystem) Trash(context.Context, []string) error { return errors.New("unexpected Trash") }
func (f fakeFileSystem) Delete(context.Context, string) error  { return errors.New("unexpected Delete") }

func commonEntry(name, path string, kind core.Kind, typeName string, size int64, sizeText string) core.Entry {
	return core.Entry{
		Name: name, Path: path, Kind: kind, Type: typeName, Size: size, SizeText: sizeText,
		Metadata: core.Metadata{Name: name, Type: typeName, Size: size},
	}
}

func TestExplorerListsStartFolderEntriesWithNameTypeAndSize(t *testing.T) {
	files := fakeFileSystem{infos: []core.FileInfo{
		{Name: "notes.txt", Path: "/start/notes.txt", Size: 12},
		{Name: "holiday.jpg", Path: "/start/holiday.jpg", Size: 2048},
		{Name: "Raw.CR2", Path: "/start/Raw.CR2", Size: 4096},
		{Name: "sub", Path: "/start/sub", IsFolder: true, Size: 4096},
		{Name: "noext", Path: "/start/noext", Size: 7},
	}}

	got, err := core.NewExplorer(files).ListFolder(context.Background(), "/start")
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}

	want := []core.Entry{
		commonEntry("sub", "/start/sub", core.FolderKind, "Folder", 4096, "4.0 KiB"),
		commonEntry("holiday.jpg", "/start/holiday.jpg", core.FileKind, "JPEG Photo", 2048, "2.0 KiB"),
		commonEntry("noext", "/start/noext", core.FileKind, "File", 7, "7 B"),
		commonEntry("notes.txt", "/start/notes.txt", core.FileKind, "Text File", 12, "12 B"),
		commonEntry("Raw.CR2", "/start/Raw.CR2", core.FileKind, "CR2 Photo", 4096, "4.0 KiB"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListFolder entries:\n got: %#v\nwant: %#v", got, want)
	}
}
