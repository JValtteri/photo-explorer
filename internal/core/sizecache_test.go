package core_test

import (
	"context"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// sizeTreeFS is /p with child Folders a (1 KiB) and b (2 KiB), and a
// source File /src/x.jpg (4 KiB) to copy and move around.
func sizeTreeFS() *testFS {
	files := newTestFS("/p",
		testFSEntry{name: "a", isFolder: true},
		testFSEntry{name: "b", isFolder: true},
	)
	files.add("/p/a", "a.jpg", false, 1024)
	files.add("/p/b", "b.jpg", false, 2048)
	files.add("/", "p", true, 0)
	files.add("/", "src", true, 0)
	files.add("/src", "x.jpg", false, 4096)
	return files
}

func sizeText(t *testing.T, entries []core.Entry, name string) string {
	t.Helper()
	return entryByName(t, entries, name).Metadata.FieldText(core.SizeField)
}

func TestChildFolderSizesSurviveTheGracePeriodCancel(t *testing.T) {
	clock := &manualClock{}
	files := &testFS{
		listings: map[string][]core.FileInfo{
			"/photos": {
				{Name: "fast", Path: "/photos/fast", IsFolder: true},
				{Name: "slow", Path: "/photos/slow", IsFolder: true},
			},
			"/photos/fast": {{Name: "a.jpg", Path: "/photos/fast/a.jpg", Size: 1024}},
			"/photos/slow": {{Name: "b.jpg", Path: "/photos/slow/b.jpg", Size: 2048}},
			"/other":       nil,
		},
		blockFolder: "/photos/slow",
		started:     make(chan string, 4),
		release:     make(chan struct{}),
		cancelled:   make(chan string, 4),
	}
	explorer := mustExplorer(t, files, core.WithClock(clock))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if sizeText(t, explorer.Entries(), "fast") == "1.0 KiB" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fast was not measured")
		}
	}
	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}
	clock.Advance(5 * time.Second)
	select {
	case <-files.cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("slow was not cancelled after the grace period")
	}

	entries, err := explorer.Back(ctx)
	if err != nil {
		t.Fatalf("Back: %v", err)
	}
	if got := sizeText(t, entries, "fast"); got != "1.0 KiB" {
		t.Errorf("fast after the grace period = %q, want the cached 1.0 KiB", got)
	}
	if got := sizeText(t, entries, "slow"); got != core.CalculatingText {
		t.Errorf("slow after the grace period = %q, want calculating", got)
	}
	close(files.release)
	entries = waitChildSizes(t, explorer)
	if got := sizeText(t, entries, "slow"); got != "2.0 KiB" {
		t.Errorf("slow = %q, want 2.0 KiB", got)
	}
	if status := waitFolderSize(t, explorer); status.Size != 3072 {
		t.Errorf("total = %#v, want 3072", status)
	}
	if got := files.listCount("/photos/fast"); got != 1 {
		t.Errorf("List calls for /photos/fast = %d, want 1 (cached)", got)
	}
	if got := files.listCount("/photos/slow"); got != 2 {
		t.Errorf("List calls for /photos/slow = %d, want 2 (measured anew)", got)
	}
}

func TestCachedChildSizeIsTheFolderTotalAndBack(t *testing.T) {
	files := sizeTreeFS()
	files.add("/p/a", "deep", true, 0)
	files.add("/p/a/deep", "d.jpg", false, 512)
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	ctx := context.Background()

	// Shown first, /p/a's finished total becomes its size in /p, so its
	// subtree is not walked again for /p.
	if _, err := explorer.Open(ctx, "/p/a"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitChildSizes(t, explorer)
	if status := waitFolderSize(t, explorer); status.Size != 1536 {
		t.Errorf("/p/a total = %#v, want 1536", status)
	}
	if _, err := explorer.Navigate(ctx, "/p"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	entries := waitChildSizes(t, explorer)
	if got := sizeText(t, entries, "a"); got != "1.5 KiB" {
		t.Errorf("a = %q, want 1.5 KiB", got)
	}
	if got := files.listCount("/p/a"); got != 1 {
		t.Errorf("List calls for /p/a = %d, want 1 (its own listing only)", got)
	}
	if got := files.listCount("/p/a/deep"); got != 1 {
		t.Errorf("List calls for /p/a/deep = %d, want 1", got)
	}

	// Measured as a child, /p/b's size is its total at once when shown.
	files.add("/p/b", "slow", true, 0)
	explorer2 := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer2.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open /p: %v", err)
	}
	waitChildSizes(t, explorer2)
	files.mu.Lock()
	release := make(chan struct{})
	files.blockFolder, files.started, files.release = "/p/b/slow", make(chan string, 4), release
	files.mu.Unlock()
	if _, err := explorer2.Navigate(ctx, "/p/b"); err != nil {
		t.Fatalf("Navigate /p/b: %v", err)
	}
	if status := explorer2.StatusSummary(); status.FolderSize != core.FolderSizeReady || status.Size != 2048 {
		t.Errorf("/p/b status while its child is measured = %#v, want the cached ready 2048", status)
	}
	close(release)
	waitChildSizes(t, explorer2)
}

func TestRefreshMeasuresChildFoldersAnew(t *testing.T) {
	files := sizeTreeFS()
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitChildSizes(t, explorer)
	files.add("/p/b", "new.jpg", false, 1024)
	if _, err := explorer.Refresh(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	entries := waitChildSizes(t, explorer)
	if got := sizeText(t, entries, "b"); got != "3.0 KiB" {
		t.Errorf("b after Refresh = %q, want 3.0 KiB", got)
	}
	if a, b := files.listCount("/p/a"), files.listCount("/p/b"); a != 2 || b != 2 {
		t.Errorf("List calls for a, b = %d, %d, want 2, 2", a, b)
	}
}

func TestFileOperationsInvalidateOnlyAffectedSizes(t *testing.T) {
	files := sizeTreeFS()
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	ctx := context.Background()

	// / measures /p as a child; then /p is shown.
	if _, err := explorer.Open(ctx, "/"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := sizeText(t, waitChildSizes(t, explorer), "p"); got != "3.0 KiB" {
		t.Fatalf("p = %q, want 3.0 KiB", got)
	}
	if _, err := explorer.Navigate(ctx, "/p"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	waitChildSizes(t, explorer)
	aLists, bLists := files.listCount("/p/a"), files.listCount("/p/b")

	// A paste onto the row of a measures a again, and not b.
	if _, err := explorer.Copy(ctx, []string{"/src/x.jpg"}, "/p/a"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	entries := waitChildSizes(t, explorer)
	if got := sizeText(t, entries, "a"); got != "5.0 KiB" {
		t.Errorf("a after the paste = %q, want 5.0 KiB", got)
	}
	if got := files.listCount("/p/a"); got != aLists+1 {
		t.Errorf("List calls for /p/a = %d, want %d", got, aLists+1)
	}
	if got := files.listCount("/p/b"); got != bLists {
		t.Errorf("List calls for /p/b = %d, want %d (still cached)", got, bLists)
	}
	if status := waitFolderSize(t, explorer); status.Size != 7168 {
		t.Errorf("/p total = %#v, want 7168", status)
	}

	// The ancestor's cached size of /p is stale too.
	// It is measured from /p's own total, without walking /p again.
	aLists = files.listCount("/p/a")
	if _, err := explorer.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if got := sizeText(t, waitChildSizes(t, explorer), "p"); got != "7.0 KiB" {
		t.Errorf("p after the paste = %q, want 7.0 KiB from /p's new total", got)
	}
	if got := files.listCount("/p/a"); got != aLists {
		t.Errorf("List calls for /p/a = %d, want %d (no walk)", got, aLists)
	}

	// A move out of a into b measures both again.
	if _, err := explorer.Navigate(ctx, "/p"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if _, err := explorer.Move(ctx, []string{"/p/a/x.jpg"}, "/p/b"); err != nil {
		t.Fatalf("Move: %v", err)
	}
	entries = waitChildSizes(t, explorer)
	if a, b := sizeText(t, entries, "a"), sizeText(t, entries, "b"); a != "1.0 KiB" || b != "6.0 KiB" {
		t.Errorf("a, b after the move = %q, %q, want 1.0 KiB, 6.0 KiB", a, b)
	}

	// A deleted Folder's size is not reused for a new one of that name.
	if _, err := explorer.Delete(ctx, []string{"/p/b"}, nil); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := explorer.CreateFolder(ctx, "b"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if got := sizeText(t, waitChildSizes(t, explorer), "b"); got != "0 B" {
		t.Errorf("new b = %q, want 0 B", got)
	}
	if status := waitFolderSize(t, explorer); status.Size != 1024 {
		t.Errorf("/p total after the delete = %#v, want 1024", status)
	}
}
