package core_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// statusFileSystem is a deterministic FileSystem for status-bar tests. Later
// tests add per-Folder blocking without changing the fake's public shape.
type statusFileSystem struct {
	mu          sync.Mutex
	infos       map[string][]core.FileInfo
	calls       map[string]int
	blockFolder string
	started     chan string
	release     chan struct{}
	cancelled   chan string
}

func (f *statusFileSystem) List(ctx context.Context, folder string) ([]core.FileInfo, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = make(map[string]int)
	}
	f.calls[folder]++
	f.mu.Unlock()

	if folder == f.blockFolder && f.started != nil {
		select {
		case f.started <- folder:
		default:
		}
		select {
		case <-f.release:
		case <-ctx.Done():
			if f.cancelled != nil {
				select {
				case f.cancelled <- folder:
				default:
				}
			}
			return nil, ctx.Err()
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]core.FileInfo(nil), f.infos[folder]...), nil
}

func (f *statusFileSystem) Mkdir(context.Context, string, string) error {
	return errors.New("unexpected Mkdir in status test")
}

func (f *statusFileSystem) Create(context.Context, string, string) error {
	return errors.New("unexpected Create in status test")
}

func (f *statusFileSystem) Rename(context.Context, string, string) error {
	return errors.New("unexpected Rename in status test")
}

func (f *statusFileSystem) Copy(context.Context, []string, string) error {
	return errors.New("unexpected Copy in status test")
}

func (f *statusFileSystem) Move(context.Context, []string, string) error {
	return errors.New("unexpected Move in status test")
}

func (f *statusFileSystem) TrashAvailable(context.Context, string) (bool, error) {
	return false, errors.New("unexpected TrashAvailable in status test")
}

func (f *statusFileSystem) Trash(context.Context, []string) error {
	return errors.New("unexpected Trash in status test")
}

func (f *statusFileSystem) Delete(context.Context, string) error {
	return errors.New("unexpected Delete in status test")
}

func (f *statusFileSystem) callCount(folder string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[folder]
}

// manualClock makes the five-second grace period deterministic: tests advance
// it explicitly instead of waiting on wall-clock timers.
type manualClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*manualTimer
}

type manualTimer struct {
	clock   *manualClock
	at      time.Time
	fire    func()
	stopped bool
	fired   bool
}

func (c *manualClock) AfterFunc(d time.Duration, f func()) core.Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &manualTimer{clock: c, at: c.now.Add(d), fire: f}
	c.timers = append(c.timers, timer)
	return timer
}

func (c *manualClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	due := make([]*manualTimer, 0)
	remaining := make([]*manualTimer, 0, len(c.timers))
	for _, timer := range c.timers {
		if !timer.stopped && !timer.at.After(c.now) {
			timer.fired = true
			due = append(due, timer)
			continue
		}
		remaining = append(remaining, timer)
	}
	c.timers = remaining
	c.mu.Unlock()
	for _, timer := range due {
		timer.fire()
	}
}

func (t *manualTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	active := !t.stopped && !t.fired
	t.stopped = true
	return active
}

func TestExplorerStatusSummarisesSelectedEntries(t *testing.T) {
	files := &statusFileSystem{infos: map[string][]core.FileInfo{
		"/photos": {
			{Name: "holiday.jpg", Path: "/photos/holiday.jpg", Size: 2048},
			{Name: "Raw.CR2", Path: "/photos/Raw.CR2", Size: 4096},
			{Name: "notes.txt", Path: "/photos/notes.txt", Size: 12},
		},
	}}
	explorer := core.NewExplorer(files)
	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	explorer.SetSelection([]string{"/photos/holiday.jpg", "/photos/Raw.CR2"})

	status := explorer.StatusSummary()
	if status.Kind != core.StatusSelection {
		t.Errorf("status Kind = %q, want %q", status.Kind, core.StatusSelection)
	}
	if status.Count != 2 {
		t.Errorf("status Count = %d, want 2", status.Count)
	}
	if status.Size != 6144 {
		t.Errorf("status Size = %d, want 6144", status.Size)
	}
	if status.SizeText != "6.0 KiB" {
		t.Errorf("status SizeText = %q, want %q", status.SizeText, "6.0 KiB")
	}
	if status.Text != "2 selected, 6.0 KiB" {
		t.Errorf("status Text = %q, want %q", status.Text, "2 selected, 6.0 KiB")
	}
}

func TestExplorerNavigationClearsSelectionBeforeSummarisingFolder(t *testing.T) {
	files := &statusFileSystem{infos: map[string][]core.FileInfo{
		"/a": {{Name: "a.txt", Path: "/a/a.txt", Size: 1024}},
		"/b": {{Name: "b.txt", Path: "/b/b.txt", Size: 2048}},
	}}
	explorer := core.NewExplorer(files)
	if _, err := explorer.Open(context.Background(), "/a"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	explorer.SetSelection([]string{"/a/a.txt"})
	if got := explorer.StatusSummary().Kind; got != core.StatusSelection {
		t.Fatalf("status before Navigate = %q, want selection", got)
	}

	if _, err := explorer.Navigate(context.Background(), "/b"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if got := explorer.Selection(); len(got) != 0 {
		t.Errorf("Selection after Navigate = %#v, want empty", got)
	}
	status := explorer.StatusSummary()
	if status.Kind != core.StatusFolder || status.Count != 1 {
		t.Errorf("status after Navigate = %#v, want folder with 1 Entry", status)
	}
}

func TestExplorerStatusShowsFolderCountAndBackgroundTotal(t *testing.T) {
	files := &statusFileSystem{
		infos: map[string][]core.FileInfo{
			"/photos": {
				{Name: "holiday.jpg", Path: "/photos/holiday.jpg", Size: 2048},
				{Name: "notes.txt", Path: "/photos/notes.txt", Size: 12},
				{Name: "sub", Path: "/photos/sub", IsFolder: true},
			},
			"/photos/sub": {
				{Name: "Raw.CR2", Path: "/photos/sub/Raw.CR2", Size: 4096},
			},
		},
		blockFolder: "/photos/sub",
		started:     make(chan string, 1),
		release:     make(chan struct{}),
	}
	explorer := core.NewExplorer(files)
	changes := make(chan core.StatusBar, 8)
	stop := explorer.OnStatusChanged(func(status core.StatusBar) { changes <- status })
	defer stop()

	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Hold the scan in progress so the "calculating…" snapshot is deterministic
	// even when the race detector slows the test goroutine down.
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Folder size scan did not start")
	}

	status := explorer.StatusSummary()
	if status.Kind != core.StatusFolder || status.Count != 3 {
		t.Fatalf("initial status = %#v, want folder with 3 Entries", status)
	}
	if status.FolderSize != core.FolderSizeCalculating || status.Text != "3 Entries, calculating…" {
		t.Fatalf("initial status = %#v, want calculating…", status)
	}
	close(files.release)

	for {
		select {
		case status = <-changes:
			if status.FolderSize == core.FolderSizeReady {
				goto ready
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Folder size scan did not finish")
		}
	}
ready:
	if status.Size != 6156 || status.SizeText != "6.0 KiB" {
		t.Errorf("ready status size = %d/%q, want 6156/6.0 KiB", status.Size, status.SizeText)
	}
	if status.Text != "3 Entries, 6.0 KiB" {
		t.Errorf("ready status Text = %q, want %q", status.Text, "3 Entries, 6.0 KiB")
	}
	if got := explorer.StatusSummary(); got.Text != status.Text {
		t.Errorf("Status after ready notification = %q, want %q", got.Text, status.Text)
	}
}

func TestExplorerBrowsingDoesNotWaitForFolderSizeScan(t *testing.T) {
	files := &statusFileSystem{
		infos: map[string][]core.FileInfo{
			"/photos": {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
			"/photos/sub": {
				{Name: "Raw.CR2", Path: "/photos/sub/Raw.CR2", Size: 4096},
			},
			"/other": {{Name: "notes.txt", Path: "/other/notes.txt", Size: 12}},
		},
		blockFolder: "/photos/sub",
		started:     make(chan string, 1),
		release:     make(chan struct{}),
	}
	explorer := core.NewExplorer(files, core.WithClock(&manualClock{}))
	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Folder size scan did not start")
	}

	navigated := make(chan error, 1)
	go func() {
		_, err := explorer.Navigate(context.Background(), "/other")
		navigated <- err
	}()
	select {
	case err := <-navigated:
		if err != nil {
			t.Fatalf("Navigate: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Navigate blocked on the Folder size scan")
	}

	status := explorer.StatusFor("/photos")
	if status.FolderSize != core.FolderSizeCalculating {
		t.Errorf("status for Folder left behind = %#v, want calculating", status)
	}
	current := explorer.StatusSummary()
	if current.Folder != "/other" || current.Count != 1 {
		t.Errorf("current status = %#v, want /other with 1 Entry", current)
	}
	if got := files.callCount("/photos/sub"); got != 1 {
		t.Errorf("List calls for /photos/sub = %d, want 1", got)
	}
	close(files.release)
}

func TestExplorerReturnWithinGraceContinuesFolderSizeScan(t *testing.T) {
	clock := &manualClock{}
	files := &statusFileSystem{
		infos: map[string][]core.FileInfo{
			"/photos": {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
			"/photos/sub": {
				{Name: "Raw.CR2", Path: "/photos/sub/Raw.CR2", Size: 4096},
			},
			"/other": {{Name: "notes.txt", Path: "/other/notes.txt", Size: 12}},
		},
		blockFolder: "/photos/sub",
		started:     make(chan string, 2),
		release:     make(chan struct{}),
	}
	explorer := core.NewExplorer(files, core.WithClock(clock))
	changes := make(chan core.StatusBar, 16)
	stop := explorer.OnStatusChanged(func(status core.StatusBar) { changes <- status })
	defer stop()

	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Folder size scan did not start")
	}
	if _, err := explorer.Navigate(context.Background(), "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}

	clock.Advance(4 * time.Second)
	if _, err := explorer.Navigate(context.Background(), "/photos"); err != nil {
		t.Fatalf("Navigate back within grace: %v", err)
	}
	if got := files.callCount("/photos/sub"); got != 1 {
		t.Fatalf("List calls for /photos/sub after early return = %d, want 1", got)
	}
	if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeCalculating {
		t.Errorf("status after early return = %#v, want calculating", status)
	}

	close(files.release)
	for {
		select {
		case status := <-changes:
			if status.Folder == "/photos" && status.FolderSize == core.FolderSizeReady {
				if status.Size != 4096 || status.Text != "1 Entry, 4.0 KiB" {
					t.Errorf("continued scan status = %#v, want 4096/1 Entry, 4.0 KiB", status)
				}
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatal("continued Folder size scan did not finish")
		}
	}
}

func TestExplorerGraceExpiryCancelsAndReturnRestartsFolderSizeScan(t *testing.T) {
	clock := &manualClock{}
	files := &statusFileSystem{
		infos: map[string][]core.FileInfo{
			"/photos": {{Name: "sub", Path: "/photos/sub", IsFolder: true}},
			"/photos/sub": {
				{Name: "Raw.CR2", Path: "/photos/sub/Raw.CR2", Size: 4096},
			},
			"/other": {{Name: "notes.txt", Path: "/other/notes.txt", Size: 12}},
		},
		blockFolder: "/photos/sub",
		started:     make(chan string, 4),
		cancelled:   make(chan string, 4),
		release:     make(chan struct{}),
	}
	explorer := core.NewExplorer(files, core.WithClock(clock))
	changes := make(chan core.StatusBar, 16)
	stop := explorer.OnStatusChanged(func(status core.StatusBar) { changes <- status })
	defer stop()

	if _, err := explorer.Open(context.Background(), "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Folder size scan did not start")
	}
	if _, err := explorer.Navigate(context.Background(), "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}

	clock.Advance(5 * time.Second)
	select {
	case folder := <-files.cancelled:
		if folder != "/photos/sub" {
			t.Errorf("cancelled List folder = %q, want /photos/sub", folder)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("grace period did not cancel the Folder size scan")
	}

	cancelled := explorer.StatusFor("/photos")
	if cancelled.FolderSize != core.FolderSizeCancelled {
		t.Errorf("cancelled status = %#v, want cancelled", cancelled)
	}
	if cancelled.Text != "1 Entry, —" || cancelled.Size != 0 {
		t.Errorf("cancelled status = %#v, want no partial total", cancelled)
	}

	if _, err := explorer.Navigate(context.Background(), "/photos"); err != nil {
		t.Fatalf("Navigate back after cancellation: %v", err)
	}
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("return after cancellation did not restart the Folder size scan")
	}
	if got := files.callCount("/photos/sub"); got != 2 {
		t.Errorf("List calls for /photos/sub after restart = %d, want 2", got)
	}
	if status := explorer.StatusSummary(); status.FolderSize != core.FolderSizeCalculating {
		t.Errorf("status after restart = %#v, want calculating", status)
	}

	close(files.release)
	for {
		select {
		case status := <-changes:
			if status.Folder == "/photos" && status.FolderSize == core.FolderSizeReady && status.Size == 4096 {
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatal("restarted Folder size scan did not finish")
		}
	}
}
