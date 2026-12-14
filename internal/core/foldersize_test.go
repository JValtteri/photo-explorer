package core_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// treeFS serves listings from a map and fails the paths in denied, the way an
// unreadable Folder fails on a real filesystem.
func treeFS(listings map[string][]core.FileInfo, denied ...string) *testFS {
	refuse := make(map[string]bool, len(denied))
	for _, p := range denied {
		refuse[p] = true
	}
	files := &testFS{listings: listings}
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if refuse[folder] {
			return nil, errors.New("list folder " + folder + ": permission denied")
		}
		return append([]core.FileInfo(nil), listings[folder]...), nil
	}
	return files
}

// waitFolderSize waits until the current Folder's size scan has ended.
func waitFolderSize(t *testing.T, explorer *core.Explorer) core.StatusBar {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeCalculating {
			return status
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("Folder size scan did not finish")
	return core.StatusBar{}
}

func TestFolderSizeSkipsUnreadableChildFolders(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/home": {
			{Name: "a.jpg", Path: "/home/a.jpg", Size: 1000},
			{Name: "private", Path: "/home/private", IsFolder: true},
			{Name: "sub", Path: "/home/sub", IsFolder: true},
		},
		"/home/sub": {
			{Name: "locked", Path: "/home/sub/locked", IsFolder: true},
			{Name: "b.jpg", Path: "/home/sub/b.jpg", Size: 24},
		},
	}, "/home/private", "/home/sub/locked")
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/home"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	status := waitFolderSize(t, explorer)
	if status.FolderSize != core.FolderSizeReady || status.Size != 1024 {
		t.Errorf("status = %#v, want ready with 1024 bytes from the readable Files", status)
	}
}

func TestFolderSizeDoesNotFollowSymlinkedFolders(t *testing.T) {
	// A Wine prefix links z: to /, which would loop back into the scan.
	files := treeFS(map[string][]core.FileInfo{
		"/home": {
			{Name: "a.jpg", Path: "/home/a.jpg", Size: 2048},
			{Name: "z:", Path: "/home/z:", IsFolder: true, IsSymlink: true},
		},
		"/home/z:": {
			{Name: "home", Path: "/home/z:/home", IsFolder: true},
			{Name: "huge", Path: "/home/z:/huge", Size: 1 << 40},
		},
	})
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/home"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	status := waitFolderSize(t, explorer)
	if status.FolderSize != core.FolderSizeReady || status.Size != 2048 {
		t.Errorf("status = %#v, want ready with 2048 bytes", status)
	}
	if got := files.listCount("/home/z:"); got != 0 {
		t.Errorf("List calls through the symlink = %d, want 0", got)
	}
}

func TestFolderSizeStaysOnTheFolderFilesystem(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/home": {
			{Name: "a.jpg", Path: "/home/a.jpg", Size: 4096, Filesystem: "disk"},
			{Name: "nas", Path: "/home/nas", IsFolder: true, Filesystem: "network"},
			{Name: "sub", Path: "/home/sub", IsFolder: true, Filesystem: "disk"},
		},
		"/home/nas": {{Name: "big.raw", Path: "/home/nas/big.raw", Size: 1 << 30}},
		"/home/sub": {{Name: "b.jpg", Path: "/home/sub/b.jpg", Size: 1024}},
	})
	files.stats = map[string]core.FileInfo{
		"/home": {Name: "home", Path: "/home", IsFolder: true, Filesystem: "disk"},
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/home"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	status := waitFolderSize(t, explorer)
	if status.FolderSize != core.FolderSizeReady || status.Size != 5120 {
		t.Errorf("status = %#v, want ready with 5120 bytes from the Folder's own filesystem", status)
	}
	if got := files.listCount("/home/nas"); got != 0 {
		t.Errorf("List calls on the other filesystem = %d, want 0", got)
	}
}
