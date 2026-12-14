package core_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// waitChildSizes waits until no child Folder of the listing is calculating.
func waitChildSizes(t *testing.T, explorer *core.Explorer) []core.Entry {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		entries := explorer.Entries()
		calculating := false
		for _, entry := range entries {
			if entry.Metadata.FolderSize == core.FolderSizeCalculating {
				calculating = true
			}
		}
		if !calculating {
			return entries
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("child Folder sizes did not finish")
	return nil
}

func TestChildFolderSizesStreamIntoTheSizeField(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/photos": {
			{Name: "a", Path: "/photos/a", IsFolder: true},
			{Name: "b", Path: "/photos/b", IsFolder: true},
			{Name: "notes.txt", Path: "/photos/notes.txt", Size: 12},
		},
		"/photos/a":      {{Name: "x.jpg", Path: "/photos/a/x.jpg", Size: 1024}},
		"/photos/b":      {{Name: "deep", Path: "/photos/b/deep", IsFolder: true}, {Name: "y.jpg", Path: "/photos/b/y.jpg", Size: 2048}},
		"/photos/b/deep": {{Name: "z.jpg", Path: "/photos/b/deep/z.jpg", Size: 4096}},
	})
	gate := make(chan struct{})
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if folder != "/photos" {
			<-gate
		}
		return list(ctx, folder)
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	var mu sync.Mutex
	var updates []core.FolderSizesUpdate
	stop := explorer.OnFolderSizesChanged(func(update core.FolderSizesUpdate) {
		mu.Lock()
		updates = append(updates, update)
		mu.Unlock()
	})
	defer stop()

	entries, err := explorer.Open(context.Background(), "/photos")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, name := range []string{"a", "b"} {
		entry := entryByName(t, entries, name)
		if entry.Metadata.FolderSize != core.FolderSizeCalculating || entry.Metadata.FieldText(core.SizeField) != core.CalculatingText {
			t.Errorf("%s before its scan = %q %q, want calculating", name, entry.Metadata.FolderSize, entry.Metadata.FieldText(core.SizeField))
		}
		if entry.Metadata.Has(core.SizeField) {
			t.Errorf("%s has a Size value while calculating", name)
		}
	}
	if text := entryByName(t, entries, "notes.txt").Metadata.FieldText(core.SizeField); text != "12 B" {
		t.Errorf("File Size = %q, want 12 B", text)
	}

	close(gate)
	entries = waitChildSizes(t, explorer)
	for name, want := range map[string]string{"a": "1.0 KiB", "b": "6.0 KiB"} {
		entry := entryByName(t, entries, name)
		if entry.Metadata.FolderSize != core.FolderSizeReady || entry.Metadata.FieldText(core.SizeField) != want || entry.SizeText != want {
			t.Errorf("%s = %q %q, want ready %s", name, entry.Metadata.FolderSize, entry.Metadata.FieldText(core.SizeField), want)
		}
	}
	// The Entry's own Size stays the listed size, so selection totals do
	// not change.
	if size := entryByName(t, entries, "b").Size; size != 0 {
		t.Errorf("Entry Size of b = %d, want the listed 0", size)
	}

	mu.Lock()
	defer mu.Unlock()
	changed := map[string]bool{}
	for _, update := range updates {
		if update.Folder != "/photos" {
			t.Errorf("update for %q, want /photos", update.Folder)
		}
		for _, p := range update.Changed {
			changed[p] = true
		}
	}
	if !changed["/photos/a"] || !changed["/photos/b"] || len(changed) != 2 {
		t.Errorf("changed Paths = %v, want /photos/a and /photos/b", changed)
	}
}

func TestChildFolderSizesUseBoundedWorkers(t *testing.T) {
	listings := map[string][]core.FileInfo{"/photos": nil}
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		child := "/photos/" + name
		listings["/photos"] = append(listings["/photos"], core.FileInfo{Name: name, Path: child, IsFolder: true})
		listings[child] = []core.FileInfo{{Name: "x", Path: child + "/x", Size: 1}}
	}
	files := treeFS(listings)
	gate := make(chan struct{})
	var mu sync.Mutex
	inFlight, most := 0, 0
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if folder != "/photos" {
			mu.Lock()
			inFlight++
			most = max(most, inFlight)
			mu.Unlock()
			<-gate
			mu.Lock()
			inFlight--
			mu.Unlock()
		}
		return list(ctx, folder)
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	entries := waitChildSizes(t, explorer)
	mu.Lock()
	defer mu.Unlock()
	// The child Folder sizes are the only walk: two workers.
	if most > 2 {
		t.Errorf("child Folder Lists in flight = %d, want at most 2", most)
	}
	for _, entry := range entries {
		if entry.Metadata.FieldText(core.SizeField) != "1 B" {
			t.Errorf("%s Size = %q, want 1 B", entry.Name, entry.Metadata.FieldText(core.SizeField))
		}
	}
}

func TestChildFolderSizesContinueWithinGraceAndRestartAfterIt(t *testing.T) {
	clock := &manualClock{}
	files := &testFS{
		listings: map[string][]core.FileInfo{
			"/photos":     {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
			"/photos/sub": {{Name: "Raw.CR2", Path: "/photos/sub/Raw.CR2", Size: 4096}},
			"/other":      {{Name: "notes.txt", Path: "/other/notes.txt", Size: 12}},
		},
		blockFolder: "/photos/sub",
		started:     make(chan string, 4),
		release:     make(chan struct{}),
		cancelled:   make(chan string, 4),
	}
	explorer := mustExplorer(t, files, core.WithClock(clock))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("scan did not start")
	}
	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}

	// Back within the grace period: nothing is listed again and the child
	// Folder is still calculating.
	clock.Advance(4 * time.Second)
	entries, err := explorer.Navigate(ctx, "/photos")
	if err != nil {
		t.Fatalf("Navigate back within grace: %v", err)
	}
	if text := entryByName(t, entries, "sub").Metadata.FieldText(core.SizeField); text != core.CalculatingText {
		t.Errorf("sub after early return = %q, want %q", text, core.CalculatingText)
	}
	// sub is walked once, for its size, which also feeds the total.
	if got := files.listCount("/photos/sub"); got != 1 {
		t.Errorf("List calls for /photos/sub after early return = %d, want 1", got)
	}

	// Away past the grace period: the scan is cancelled, and showing
	// /photos again measures sub anew.
	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away again: %v", err)
	}
	clock.Advance(5 * time.Second)
	select {
	case <-files.cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("scan was not cancelled after the grace period")
	}
	entries, err = explorer.Navigate(ctx, "/photos")
	if err != nil {
		t.Fatalf("Navigate back after grace: %v", err)
	}
	if text := entryByName(t, entries, "sub").Metadata.FieldText(core.SizeField); text != core.CalculatingText {
		t.Errorf("sub after late return = %q, want %q", text, core.CalculatingText)
	}
	close(files.release)
	entries = waitChildSizes(t, explorer)
	if text := entryByName(t, entries, "sub").Metadata.FieldText(core.SizeField); text != "4.0 KiB" {
		t.Errorf("sub after the restarted scan = %q, want 4.0 KiB", text)
	}
	if got := files.listCount("/photos/sub"); got != 2 {
		t.Errorf("List calls for /photos/sub = %d, want 2 (the scan restarted once)", got)
	}
}

func TestChildFolderSizesAreKeptWhenReturningWithinGrace(t *testing.T) {
	clock := &manualClock{}
	files := treeFS(map[string][]core.FileInfo{
		"/photos":     {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
		"/photos/sub": {{Name: "a.jpg", Path: "/photos/sub/a.jpg", Size: 2048}},
		"/other":      nil,
	})
	explorer := mustExplorer(t, files, core.WithClock(clock))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitChildSizes(t, explorer)
	waitFolderSize(t, explorer)
	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}
	clock.Advance(4 * time.Second)
	entries, err := explorer.Back(ctx)
	if err != nil {
		t.Fatalf("Back: %v", err)
	}
	if text := entryByName(t, entries, "sub").Metadata.FieldText(core.SizeField); text != "2.0 KiB" {
		t.Errorf("sub after early return = %q, want the finished 2.0 KiB", text)
	}
	if got := files.listCount("/photos/sub"); got != 1 {
		t.Errorf("List calls for /photos/sub = %d, want 1 (no rescan)", got)
	}
}

func TestSortBySizeUsesChildFolderSizesWithUnknownLast(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/p": {
			{Name: "big", Path: "/p/big", IsFolder: true},
			{Name: "small", Path: "/p/small", IsFolder: true},
			{Name: "slow", Path: "/p/slow", IsFolder: true},
			{Name: "file.txt", Path: "/p/file.txt", Size: 1},
		},
		"/p/big":   {{Name: "b", Path: "/p/big/b", Size: 9000}},
		"/p/small": {{Name: "s", Path: "/p/small/s", Size: 10}},
		"/p/slow":  {{Name: "w", Path: "/p/slow/w", Size: 5000}},
	})
	gate := make(chan struct{})
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if folder == "/p/slow" {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return list(ctx, folder)
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitFor := func(name, text string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if entryByName(t, explorer.Entries(), name).Metadata.FieldText(core.SizeField) == text {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s never showed %q", name, text)
	}
	waitFor("big", "8.8 KiB")
	waitFor("small", "10 B")

	if err := explorer.ClickFieldHeader(ctx, core.SizeField); err != nil {
		t.Fatalf("ClickFieldHeader: %v", err)
	}
	if got, want := names(explorer.Entries()), []string{"small", "big", "slow", "file.txt"}; !equalStrings(got, want) {
		t.Errorf("Size ascending = %v, want %v", got, want)
	}
	if err := explorer.ClickFieldHeader(ctx, core.SizeField); err != nil {
		t.Fatalf("ClickFieldHeader: %v", err)
	}
	if got, want := names(explorer.Entries()), []string{"big", "small", "slow", "file.txt"}; !equalStrings(got, want) {
		t.Errorf("Size descending = %v, want %v", got, want)
	}

	// The slow Folder's size arrives and is sorted in.
	close(gate)
	waitFor("slow", "4.9 KiB")
	if got, want := names(explorer.Entries()), []string{"big", "slow", "small", "file.txt"}; !equalStrings(got, want) {
		t.Errorf("Size descending after slow finished = %v, want %v", got, want)
	}
}

func TestChildFolderSizesSkipLinksAndOtherFilesystems(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/home": {
			{Name: "z:", Path: "/home/z:", IsFolder: true, IsSymlink: true},
			{Name: "nas", Path: "/home/nas", IsFolder: true, Filesystem: "network"},
			{Name: "sub", Path: "/home/sub", IsFolder: true, Filesystem: "disk"},
		},
		"/home/z:":  {{Name: "huge", Path: "/home/z:/huge", Size: 1 << 40}},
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
	entries := waitChildSizes(t, explorer)
	waitFolderSize(t, explorer)
	// A linked Folder has no size: blank, not "0 B".
	for name, want := range map[string]string{"z:": "", "nas": core.CancelledSizeText, "sub": "1.0 KiB"} {
		if text := entryByName(t, entries, name).Metadata.FieldText(core.SizeField); text != want {
			t.Errorf("%s Size = %q, want %q", name, text, want)
		}
	}
	for _, folder := range []string{"/home/z:", "/home/nas"} {
		if got := files.listCount(folder); got != 0 {
			t.Errorf("List calls for %s = %d, want 0", folder, got)
		}
	}
}

func TestFolderSizeFieldText(t *testing.T) {
	for state, want := range map[core.FolderSizeState]string{
		core.FolderSizeCalculating: core.CalculatingText,
		core.FolderSizeCancelled:   core.CancelledSizeText,
		core.FolderSizeLink:        "",
		core.FolderSizeReady:       "2.0 KiB",
		"":                         "2.0 KiB",
	} {
		metadata := core.Metadata{Size: 2048, FolderSize: state}
		if got := metadata.FieldText(core.SizeField); got != want {
			t.Errorf("FieldText with %q = %q, want %q", state, got, want)
		}
	}
}

func TestFolderTotalWalksEachSubtreeOnce(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/photos": {
			{Name: "a", Path: "/photos/a", IsFolder: true},
			{Name: "b", Path: "/photos/b", IsFolder: true},
			{Name: "top.jpg", Path: "/photos/top.jpg", Size: 100},
			{Name: "link.jpg", Path: "/photos/link.jpg", Size: 7, IsSymlink: true},
		},
		"/photos/a":      {{Name: "x.jpg", Path: "/photos/a/x.jpg", Size: 1000}},
		"/photos/b":      {{Name: "deep", Path: "/photos/b/deep", IsFolder: true}, {Name: "y.jpg", Path: "/photos/b/y.jpg", Size: 20}},
		"/photos/b/deep": {{Name: "z.jpg", Path: "/photos/b/deep/z.jpg", Size: 3}},
	})
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	status := waitFolderSize(t, explorer)
	if status.FolderSize != core.FolderSizeReady || status.Size != 1123 {
		t.Errorf("status = %#v, want ready with 1123 bytes", status)
	}
	for _, folder := range []string{"/photos", "/photos/a", "/photos/b", "/photos/b/deep"} {
		if got := files.listCount(folder); got != 1 {
			t.Errorf("List calls for %s = %d, want 1", folder, got)
		}
	}
}

func TestFolderTotalWaitsForEveryChildFolder(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/p": {
			{Name: "fast", Path: "/p/fast", IsFolder: true},
			{Name: "slow", Path: "/p/slow", IsFolder: true},
			{Name: "f.txt", Path: "/p/f.txt", Size: 1},
		},
		"/p/fast": {{Name: "a", Path: "/p/fast/a", Size: 10}},
		"/p/slow": {{Name: "b", Path: "/p/slow/b", Size: 100}},
	})
	gate := make(chan struct{})
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if folder == "/p/slow" {
			<-gate
		}
		return list(ctx, folder)
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	changes := make(chan core.StatusBar, 16)
	stop := explorer.OnStatusChanged(func(status core.StatusBar) { changes <- status })
	defer stop()
	if _, err := explorer.Open(context.Background(), "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitText := func(name, text string) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if entryByName(t, explorer.Entries(), name).Metadata.FieldText(core.SizeField) == text {
				return
			}
		}
		t.Fatalf("%s never showed %q", name, text)
	}
	waitText("fast", "10 B")
	if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeCalculating || status.Text != "3 Entries, calculating…" {
		t.Errorf("status with slow still measuring = %#v, want calculating", status)
	}
	close(gate)
	for {
		select {
		case status := <-changes:
			if status.FolderSize == core.FolderSizeReady {
				if status.Size != 111 {
					t.Errorf("total = %d, want 111", status.Size)
				}
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatal("total never became ready")
		}
	}
}

func TestSelectionTotalsIncludeChildFolderSizes(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/p": {
			{Name: "done", Path: "/p/done", IsFolder: true},
			{Name: "slow", Path: "/p/slow", IsFolder: true},
			{Name: "link", Path: "/p/link", IsFolder: true, IsSymlink: true, Size: 9},
			{Name: "f.txt", Path: "/p/f.txt", Size: 24},
		},
		"/p/done": {{Name: "a", Path: "/p/done/a", Size: 2000}},
		"/p/slow": {{Name: "b", Path: "/p/slow/b", Size: 1 << 20}},
	})
	gate := make(chan struct{})
	list := files.onList
	files.onList = func(ctx context.Context, folder string) ([]core.FileInfo, error) {
		if folder == "/p/slow" {
			<-gate
		}
		return list(ctx, folder)
	}
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	for deadline := time.Now().Add(2 * time.Second); entryByName(t, explorer.Entries(), "done").Metadata.FolderSize != core.FolderSizeReady; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("done was never measured")
		}
	}

	explorer.SetSelection([]string{"/p/done", "/p/f.txt", "/p/link"})
	status := explorer.StatusSummary()
	if status.Size != 2024 || status.FolderSize != core.FolderSizeReady || status.Text != "3 selected, 2.0 KiB" {
		t.Errorf("selection without unknown sizes = %#v, want 2024 bytes, ready", status)
	}

	explorer.SetSelection([]string{"/p/done", "/p/slow"})
	status = explorer.StatusSummary()
	if status.FolderSize != core.FolderSizeCalculating || status.Text != "2 selected, ≥ 2.0 KiB, calculating…" {
		t.Errorf("selection with slow measuring = %#v, want ≥ 2.0 KiB, calculating…", status)
	}
	explorer.SetSelection([]string{"/p/slow"})
	if status := explorer.StatusSummary(); status.Text != "1 selected, calculating…" {
		t.Errorf("selection of only slow = %q, want calculating…", status.Text)
	}

	explorer.SetSelection([]string{"/p/done", "/p/slow"})
	close(gate)
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		status = explorer.StatusSummary()
		if status.FolderSize == core.FolderSizeReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("selection total never became ready")
		}
	}
	if status.Size != 2000+1<<20 || status.Text != "2 selected, 1.0 MiB" {
		t.Errorf("selection after slow finished = %#v, want %d bytes", status, 2000+1<<20)
	}
}

func TestLinkedChildFolderSortsWithUnknownSizes(t *testing.T) {
	files := treeFS(map[string][]core.FileInfo{
		"/p": {
			{Name: "link", Path: "/p/link", IsFolder: true, IsSymlink: true},
			{Name: "sub", Path: "/p/sub", IsFolder: true},
		},
		"/p/sub": {{Name: "a", Path: "/p/sub/a", Size: 5}},
	})
	explorer := mustExplorer(t, files, core.WithClock(&manualClock{}))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitChildSizes(t, explorer)
	link := entryByName(t, explorer.Entries(), "link")
	if link.Metadata.FolderSize != core.FolderSizeLink || link.Metadata.Has(core.SizeField) || link.SizeText != "" {
		t.Errorf("link = %q %q, want a link with no Size", link.Metadata.FolderSize, link.SizeText)
	}
	for range 2 {
		if err := explorer.ClickFieldHeader(ctx, core.SizeField); err != nil {
			t.Fatalf("ClickFieldHeader: %v", err)
		}
		if got, want := names(explorer.Entries()), []string{"sub", "link"}; !equalStrings(got, want) {
			t.Errorf("Size sort = %v, want %v", got, want)
		}
	}
}

func TestFinishedFolderTotalIsKeptAfterGrace(t *testing.T) {
	clock := &manualClock{}
	files := treeFS(map[string][]core.FileInfo{
		"/photos":     {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
		"/photos/sub": {{Name: "a.jpg", Path: "/photos/sub/a.jpg", Size: 2048}},
		"/other":      nil,
	})
	explorer := mustExplorer(t, files, core.WithClock(clock))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitFolderSize(t, explorer)
	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}
	clock.Advance(10 * time.Second)
	if status := explorer.StatusFor("/photos"); status.FolderSize != core.FolderSizeReady || status.Size != 2048 {
		t.Errorf("status of finished Folder after grace = %#v, want ready 2048", status)
	}
	if _, err := explorer.Back(ctx); err != nil {
		t.Fatalf("Back: %v", err)
	}
	if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeReady || status.Size != 2048 {
		t.Errorf("status after return = %#v, want ready 2048", status)
	}
	if got := files.listCount("/photos/sub"); got != 1 {
		t.Errorf("List calls for /photos/sub = %d, want 1", got)
	}
}
