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
		{Name: "sub", Path: "/start/sub", Kind: core.FolderKind, Type: "Folder", Size: 4096, SizeText: "4.0 KiB"},
		{Name: "holiday.jpg", Path: "/start/holiday.jpg", Kind: core.FileKind, Type: "JPEG Photo", Size: 2048, SizeText: "2.0 KiB"},
		{Name: "noext", Path: "/start/noext", Kind: core.FileKind, Type: "File", Size: 7, SizeText: "7 B"},
		{Name: "notes.txt", Path: "/start/notes.txt", Kind: core.FileKind, Type: "Text File", Size: 12, SizeText: "12 B"},
		{Name: "Raw.CR2", Path: "/start/Raw.CR2", Kind: core.FileKind, Type: "CR2 Photo", Size: 4096, SizeText: "4.0 KiB"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListFolder entries:\n got: %#v\nwant: %#v", got, want)
	}
}
