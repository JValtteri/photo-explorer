package core_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// prefTree is a Folder with two child Folders and a File, counting the
// Lists of each child Folder.
func prefTree() (*testFS, func(string) int) {
	files := treeFS(map[string][]core.FileInfo{
		"/photos": {
			{Name: "a", Path: "/photos/a", IsFolder: true},
			{Name: "b", Path: "/photos/b", IsFolder: true},
			{Name: "notes.txt", Path: "/photos/notes.txt", Size: 12},
		},
		"/photos/a": {{Name: "x.jpg", Path: "/photos/a/x.jpg", Size: 1024}},
		"/photos/b": {{Name: "y.jpg", Path: "/photos/b/y.jpg", Size: 2048}},
		"/empty":    {{Name: "only.txt", Path: "/empty/only.txt", Size: 7}},
	})
	var mu sync.Mutex
	lists := map[string]int{}
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		mu.Lock()
		lists[folder]++
		mu.Unlock()
		return list(ctx, folder)
	}
	return files, func(folder string) int {
		mu.Lock()
		defer mu.Unlock()
		return lists[folder]
	}
}

func TestChildFolderSizesPreferenceIsOnByDefaultAndSaved(t *testing.T) {
	files, _ := prefTree()
	config := &fakeConfiguration{}
	ctx := context.Background()
	explorer, err := core.NewExplorer(ctx, files, core.WithConfiguration(config), core.WithClock(&manualClock{}))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	if !explorer.ChildFolderSizes() {
		t.Fatal("child Folder sizes are off by default")
	}
	if err := explorer.SetChildFolderSizes(ctx, false); err != nil {
		t.Fatalf("SetChildFolderSizes: %v", err)
	}
	if !config.prefs.SkipChildFolderSizes || config.saves != 1 {
		t.Fatalf("saved %+v after %d saves, want SkipChildFolderSizes", config.prefs, config.saves)
	}
	if err := explorer.SetChildFolderSizes(ctx, false); err != nil || config.saves != 1 {
		t.Errorf("setting the same value saved again (saves %d, err %v)", config.saves, err)
	}
	restarted, err := core.NewExplorer(ctx, files, core.WithConfiguration(config))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	if restarted.ChildFolderSizes() {
		t.Error("off did not survive a restart")
	}
	if err := restarted.SetChildFolderSizes(ctx, true); err != nil {
		t.Fatalf("SetChildFolderSizes: %v", err)
	}
	if config.prefs.SkipChildFolderSizes {
		t.Error("on was not saved")
	}
}

func TestChildFolderSizesOffStartsNoScans(t *testing.T) {
	files, lists := prefTree()
	config := &fakeConfiguration{prefs: core.Preferences{SkipChildFolderSizes: true}}
	explorer, err := core.NewExplorer(context.Background(), files, core.WithConfiguration(config), core.WithClock(&manualClock{}))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	entries, err := explorer.Open(context.Background(), "/photos")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if lists("/photos/a") != 0 || lists("/photos/b") != 0 {
		t.Errorf("child Folders listed %d and %d times, want 0", lists("/photos/a"), lists("/photos/b"))
	}
	for _, name := range []string{"a", "b"} {
		entry := entryByName(t, entries, name)
		if entry.Metadata.FolderSize != core.FolderSizeOff || entry.Metadata.FieldText(core.SizeField) != "" || entry.Metadata.Has(core.SizeField) {
			t.Errorf("%s = %q %q, want off and blank", name, entry.Metadata.FolderSize, entry.Metadata.FieldText(core.SizeField))
		}
	}
	if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeOff || status.Text != "3 Entries" {
		t.Errorf("status = %q (%s), want 3 Entries and no size", status.Text, status.FolderSize)
	}
	// A Folder without child Folders still has its Files' total.
	if _, err := explorer.Navigate(context.Background(), "/empty"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if status := explorer.StatusSummary(); status.Text != "1 Entry, 7 B" {
		t.Errorf("status of a Folder of Files = %q, want 1 Entry, 7 B", status.Text)
	}
}

func TestTurningChildFolderSizesOffStopsScansAndOnMeasuresAgain(t *testing.T) {
	files, _ := prefTree()
	gate := make(chan struct{})
	started := make(chan string, 4)
	cancelled := make(chan string, 4)
	list := files.onList
	var blocking sync.Mutex
	block := true
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		blocking.Lock()
		wait := block && folder != "/photos"
		blocking.Unlock()
		if wait {
			started <- folder
			select {
			case <-gate:
			case <-ctx.Done():
				cancelled <- folder
				return nil, ctx.Err()
			}
		}
		return list(ctx, folder)
	}
	ctx := context.Background()
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	var mu sync.Mutex
	var updates []core.FolderSizesUpdate
	stop := explorer.OnFolderSizesChanged(func(update core.FolderSizesUpdate) {
		mu.Lock()
		updates = append(updates, update)
		mu.Unlock()
	})
	defer stop()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("child Folder scans did not start")
		}
	}

	if err := explorer.SetChildFolderSizes(ctx, false); err != nil {
		t.Fatalf("SetChildFolderSizes off: %v", err)
	}
	for range 2 {
		select {
		case <-cancelled:
		case <-time.After(2 * time.Second):
			t.Fatal("running child Folder scans were not stopped")
		}
	}
	for _, name := range []string{"a", "b"} {
		if entry := entryByName(t, explorer.Entries(), name); entry.Metadata.FolderSize != core.FolderSizeOff {
			t.Errorf("%s after turning off = %q, want off", name, entry.Metadata.FolderSize)
		}
	}
	mu.Lock()
	if len(updates) != 1 || len(updates[0].Changed) != 2 {
		t.Errorf("updates after turning off = %+v, want one with both child Folders", updates)
	}
	mu.Unlock()
	if status := explorer.StatusSummary(); status.Text != "3 Entries" {
		t.Errorf("status after turning off = %q, want 3 Entries", status.Text)
	}

	blocking.Lock()
	block = false
	blocking.Unlock()
	if err := explorer.SetChildFolderSizes(ctx, true); err != nil {
		t.Fatalf("SetChildFolderSizes on: %v", err)
	}
	entries := waitChildSizes(t, explorer)
	for name, want := range map[string]string{"a": "1.0 KiB", "b": "2.0 KiB"} {
		if text := entryByName(t, entries, name).Metadata.FieldText(core.SizeField); text != want {
			t.Errorf("%s after turning on = %q, want %s", name, text, want)
		}
	}
	if status := waitFolderSize(t, explorer); status.FolderSize != core.FolderSizeReady || status.Size != 1024+2048+12 {
		t.Errorf("status after turning on = %+v, want ready %d", status, 1024+2048+12)
	}
}
