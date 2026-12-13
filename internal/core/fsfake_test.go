package core_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// testFS is the single configurable FileSystem fake shared by the core tests.
// It records observable port traffic (lists, opens, trash and permanent
// deletes) and can block or fail individual operations, so tests assert user-
// visible Entries and filesystem outcomes rather than Explorer internals.
type testFS struct {
	mu sync.Mutex

	// List sources. flat serves one Folder; listings and infos serve many.
	flat     []core.FileInfo
	listings map[string][]core.FileInfo
	infos    map[string]core.FileInfo

	// Open and Stat sources used by metadata and preview adapters.
	contents map[string][]byte
	stats    map[string]core.FileInfo
	onOpen   func(context.Context, string) (io.ReadCloser, error)
	onStat   func(context.Context, string) (core.FileInfo, error)
	onList   func(context.Context, string) ([]core.FileInfo, error)
	opens    map[string]int
	read     map[string]int64 // content bytes handed out by Open and OpenRandom
	listErr  error
	statErr  error
	openErr  error

	// Cancellation hooks for listing and Folder size tests.
	blockFolder  string
	started      chan string
	release      chan struct{}
	ignoreCancel bool
	cancelled    chan string
	counts       map[string]int

	// Operation outcomes.
	trashOK            bool
	trashByPath        map[string]bool
	trashed            []string
	permanentlyDeleted []string
	mkdirErr           error
	createErr          error
	renameErr          error
	copyErr            error
	moveErr            error
	trashErr           error
	deleteErr          error
}

type testFSEntry struct {
	name     string
	isFolder bool
	size     int64
}

// newTestFS builds an in-memory tree of Entries for operation tests.
func newTestFS(folder string, specs ...testFSEntry) *testFS {
	fs := &testFS{infos: make(map[string]core.FileInfo), trashOK: true}
	for _, spec := range specs {
		fs.add(folder, spec.name, spec.isFolder, spec.size)
	}
	return fs
}

func (f *testFS) add(folder, name string, isFolder bool, size int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addLocked(folder, name, isFolder, size)
}

func (f *testFS) addLocked(folder, name string, isFolder bool, size int64) {
	full := path.Join(folder, name)
	f.infos[full] = core.FileInfo{Name: name, Path: full, IsFolder: isFolder, Size: size}
}

func (f *testFS) List(ctx context.Context, folder string) ([]core.FileInfo, error) {
	f.mu.Lock()
	if f.counts == nil {
		f.counts = make(map[string]int)
	}
	f.counts[folder]++
	block, started, release, ignoreCancel, cancelled := f.blockFolder, f.started, f.release, f.ignoreCancel, f.cancelled
	onList, listErr := f.onList, f.listErr
	f.mu.Unlock()

	if folder == block && started != nil {
		if cap(started) == 0 {
			started <- folder
		} else {
			select {
			case started <- folder:
			default:
			}
		}
		if ignoreCancel {
			<-release
		} else {
			select {
			case <-release:
			case <-ctx.Done():
				if cancelled != nil {
					select {
					case cancelled <- folder:
					default:
					}
				}
				return nil, ctx.Err()
			}
		}
	}
	if onList != nil {
		return onList(ctx, folder)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if listErr != nil {
		return nil, listErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listings != nil {
		return append([]core.FileInfo(nil), f.listings[folder]...), nil
	}
	if f.infos != nil {
		infos := make([]core.FileInfo, 0)
		for _, info := range f.infos {
			if path.Dir(info.Path) == path.Clean(folder) {
				infos = append(infos, info)
			}
		}
		return infos, nil
	}
	return append([]core.FileInfo(nil), f.flat...), nil
}

func (f *testFS) Stat(ctx context.Context, p string) (core.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return core.FileInfo{}, err
	}
	f.mu.Lock()
	onStat, statErr := f.onStat, f.statErr
	info, ok := f.stats[p]
	if !ok {
		info, ok = f.infos[p]
	}
	f.mu.Unlock()
	if onStat != nil {
		return onStat(ctx, p)
	}
	if statErr != nil {
		return core.FileInfo{}, statErr
	}
	if !ok {
		return core.FileInfo{}, errors.New("Entry not found: " + p)
	}
	return info, nil
}

func (f *testFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.opens == nil {
		f.opens = make(map[string]int)
	}
	f.opens[p]++
	onOpen, openErr := f.onOpen, f.openErr
	data, ok := f.contents[p]
	f.mu.Unlock()
	if onOpen != nil {
		return onOpen(ctx, p)
	}
	if openErr != nil {
		return nil, openErr
	}
	if !ok {
		return nil, errors.New("Entry not found: " + p)
	}
	return io.NopCloser(&countingContent{fs: f, path: p, r: bytes.NewReader(append([]byte(nil), data...))}), nil
}

// OpenRandom serves the same contents as Open for positioned reads. It shares
// the open counter and the error hooks except onOpen, which returns a stream.
func (f *testFS) OpenRandom(ctx context.Context, p string) (core.RandomReader, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.opens == nil {
		f.opens = make(map[string]int)
	}
	f.opens[p]++
	openErr := f.openErr
	data, ok := f.contents[p]
	f.mu.Unlock()
	if openErr != nil {
		return nil, openErr
	}
	if !ok {
		return nil, errors.New("Entry not found: " + p)
	}
	return &countingContent{fs: f, path: p, r: bytes.NewReader(append([]byte(nil), data...))}, nil
}

// countingContent records every content byte it returns, so tests can prove a
// caller read only part of a File.
type countingContent struct {
	fs   *testFS
	path string
	r    *bytes.Reader
}

func (c *countingContent) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.fs.addRead(c.path, n)
	return n, err
}

func (c *countingContent) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(p, off)
	c.fs.addRead(c.path, n)
	return n, err
}

func (c *countingContent) Size() int64  { return c.r.Size() }
func (c *countingContent) Close() error { return nil }

func (f *testFS) addRead(p string, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.read == nil {
		f.read = make(map[string]int64)
	}
	f.read[p] += int64(n)
}

// bytesRead reports how many content bytes of one File callers have read.
func (f *testFS) bytesRead(p string) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read[p]
}

func (f *testFS) openCount(p string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens[p]
}

func (f *testFS) listCount(folder string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[folder]
}

func (f *testFS) Mkdir(ctx context.Context, folder, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.mkdirErr != nil {
		return f.mkdirErr
	}
	f.addLocked(folder, name, true, 0)
	return nil
}

func (f *testFS) Create(ctx context.Context, folder, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return f.createErr
	}
	f.addLocked(folder, name, false, 0)
	return nil
}

func (f *testFS) Rename(ctx context.Context, oldPath, newName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.renameErr != nil {
		return f.renameErr
	}
	f.renameTree(oldPath, path.Join(path.Dir(oldPath), newName))
	return nil
}

func (f *testFS) Copy(ctx context.Context, paths []string, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.copyErr != nil {
		return f.copyErr
	}
	for _, p := range paths {
		for _, key := range f.subtreeLocked(p) {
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

func (f *testFS) Move(ctx context.Context, paths []string, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.moveErr != nil {
		return f.moveErr
	}
	for _, p := range paths {
		f.renameTree(p, path.Join(destination, path.Base(p)))
	}
	return nil
}

func (f *testFS) TrashAvailable(ctx context.Context, p string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if available, ok := f.trashByPath[p]; ok {
		return available, nil
	}
	return f.trashOK, nil
}

func (f *testFS) Trash(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.trashErr != nil {
		return f.trashErr
	}
	f.trashed = append(f.trashed, paths...)
	for _, p := range paths {
		for _, key := range f.subtreeLocked(p) {
			delete(f.infos, key)
		}
	}
	return nil
}

func (f *testFS) Delete(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.permanentlyDeleted = append(f.permanentlyDeleted, p)
	for _, key := range f.subtreeLocked(p) {
		delete(f.infos, key)
	}
	return nil
}

func (f *testFS) subtreeLocked(p string) []string {
	result := []string{p}
	for key := range f.infos {
		if key != p && strings.HasPrefix(key, p+"/") {
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result
}

func (f *testFS) renameTree(oldPath, newPath string) {
	for _, key := range f.subtreeLocked(oldPath) {
		info := f.infos[key]
		delete(f.infos, key)
		info.Path = newPath + strings.TrimPrefix(key, oldPath)
		if key == oldPath {
			info.Name = path.Base(newPath)
		}
		f.infos[info.Path] = info
	}
}

func entryNames(entries []core.Entry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names
}

func infoNames(infos []core.FileInfo) []string {
	names := make([]string, 0, len(infos))
	for _, info := range infos {
		names = append(names, info.Name)
	}
	sort.Strings(names)
	return names
}

// mustExplorer hides the constructor error in tests whose focus is not setup.
func mustExplorer(t *testing.T, files core.FileSystem, options ...core.Option) *core.Explorer {
	t.Helper()
	explorer, err := core.NewExplorer(context.Background(), files, options...)
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	return explorer
}
