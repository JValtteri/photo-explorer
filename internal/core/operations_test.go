package core_test

import (
	"context"
	"errors"
	"path"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// operationsFileSystem is an in-memory FileSystem used to observe operation
// behaviour at the core seam. It owns the only state core operations can
// change, plus the trash availability reported for each Entry.
type operationsFileSystem struct {
	mu                 sync.Mutex
	infos              map[string]core.FileInfo
	trashOK            bool
	trashed            []string
	permanentlyDeleted []string
}

type fakeEntry struct {
	name     string
	isFolder bool
	size     int64
}

func newOperationsFileSystem(folder string, specs ...fakeEntry) *operationsFileSystem {
	fs := &operationsFileSystem{infos: make(map[string]core.FileInfo), trashOK: true}
	for _, spec := range specs {
		fs.add(folder, spec.name, spec.isFolder, spec.size)
	}
	return fs
}

func (f *operationsFileSystem) add(folder, name string, isFolder bool, size int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addLocked(folder, name, isFolder, size)
}

func (f *operationsFileSystem) addLocked(folder, name string, isFolder bool, size int64) {
	full := path.Join(folder, name)
	f.infos[full] = core.FileInfo{Name: name, Path: full, IsFolder: isFolder, Size: size}
}

func (f *operationsFileSystem) List(_ context.Context, folder string) ([]core.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	infos := make([]core.FileInfo, 0)
	for _, info := range f.infos {
		if path.Dir(info.Path) == path.Clean(folder) {
			infos = append(infos, info)
		}
	}
	return infos, nil
}

func (f *operationsFileSystem) subtree(p string) []string {
	result := []string{p}
	for key := range f.infos {
		if key != p && strings.HasPrefix(key, p+"/") {
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result
}

func (f *operationsFileSystem) renameTree(oldPath, newPath string) {
	for _, key := range f.subtree(oldPath) {
		info := f.infos[key]
		delete(f.infos, key)
		info.Path = newPath + strings.TrimPrefix(key, oldPath)
		if key == oldPath {
			info.Name = path.Base(newPath)
		}
		f.infos[info.Path] = info
	}
}

func (f *operationsFileSystem) Mkdir(_ context.Context, folder, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addLocked(folder, name, true, 0)
	return nil
}

func (f *operationsFileSystem) Create(_ context.Context, folder, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addLocked(folder, name, false, 0)
	return nil
}

func (f *operationsFileSystem) Rename(_ context.Context, oldPath, newName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renameTree(oldPath, path.Join(path.Dir(oldPath), newName))
	return nil
}

func (f *operationsFileSystem) Copy(_ context.Context, paths []string, destination string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range paths {
		for _, key := range f.subtree(p) {
			target := path.Join(destination, path.Base(p)) + strings.TrimPrefix(key, p)
			info := f.infos[key]
			info.Path = target
			if key == p {
				info.Name = path.Base(target)
			}
			f.infos[target] = info
		}
	}
	return nil
}

func (f *operationsFileSystem) Move(_ context.Context, paths []string, destination string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range paths {
		f.renameTree(p, path.Join(destination, path.Base(p)))
	}
	return nil
}

func (f *operationsFileSystem) TrashAvailable(_ context.Context, p string) (bool, error) {
	return f.trashOK, nil
}

func (f *operationsFileSystem) Trash(_ context.Context, paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trashed = append(f.trashed, paths...)
	for _, p := range paths {
		for _, key := range f.subtree(p) {
			delete(f.infos, key)
		}
	}
	return nil
}

func (f *operationsFileSystem) Delete(_ context.Context, p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.permanentlyDeleted = append(f.permanentlyDeleted, p)
	for _, key := range f.subtree(p) {
		delete(f.infos, key)
	}
	return nil
}

func entryNames(entries []core.Entry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names
}

func TestExplorerDeletesSelectedEntriesToTrash(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "roll", isFolder: true},
	)
	explorer := core.NewExplorer(files)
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
	files := newOperationsFileSystem("/photos", fakeEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := core.NewExplorer(files)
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

func TestExplorerDeletesPermanentlyOnlyAfterWarningIsConfirmed(t *testing.T) {
	files := newOperationsFileSystem("/photos", fakeEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := core.NewExplorer(files)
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
	files := newOperationsFileSystem("/photos", fakeEntry{name: "notes.txt", size: 12})
	files.trashOK = false
	explorer := core.NewExplorer(files)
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
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "extra.txt", size: 3},
		fakeEntry{name: "roll", isFolder: true},
	)
	files.add("/photos/roll", "inside.jpg", false, 100)
	files.add("/archive", "old.txt", false, 8)
	explorer := core.NewExplorer(files)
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

func infoNames(infos []core.FileInfo) []string {
	names := make([]string, 0, len(infos))
	for _, info := range infos {
		names = append(names, info.Name)
	}
	sort.Strings(names)
	return names
}

func TestExplorerRenamesEntryAndRefreshesDetailList(t *testing.T) {
	files := newOperationsFileSystem("/photos",
		fakeEntry{name: "notes.txt", size: 12},
		fakeEntry{name: "holiday", isFolder: true},
	)
	files.add("/photos/holiday", "inside.jpg", false, 100)
	explorer := core.NewExplorer(files)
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
	files := newOperationsFileSystem("/photos", fakeEntry{name: "notes.txt", size: 12})
	explorer := core.NewExplorer(files)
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
