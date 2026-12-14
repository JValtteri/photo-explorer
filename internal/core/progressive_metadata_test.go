package core_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// gatedReader holds every metadata read until its Path is released, so tests
// can observe a listing before, during and after metadata arrives.
type gatedReader struct {
	mu        sync.Mutex
	gates     map[string]chan struct{}
	values    map[string]core.Metadata
	fail      map[string]error
	active    int
	maxActive int
	calls     []string
	cancelled []string
	entered   chan string
}

func newGatedReader() *gatedReader {
	return &gatedReader{
		gates:   make(map[string]chan struct{}),
		values:  make(map[string]core.Metadata),
		fail:    make(map[string]error),
		entered: make(chan string, 256),
	}
}

func (r *gatedReader) gate(p string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	gate, ok := r.gates[p]
	if !ok {
		gate = make(chan struct{})
		r.gates[p] = gate
	}
	return gate
}

func (r *gatedReader) release(paths ...string) {
	for _, p := range paths {
		close(r.gate(p))
	}
}

func (r *gatedReader) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	gate := r.gate(file.Path)
	r.mu.Lock()
	r.calls = append(r.calls, file.Path)
	r.active++
	r.maxActive = max(r.maxActive, r.active)
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
	}()
	r.entered <- file.Path
	select {
	case <-ctx.Done():
		r.mu.Lock()
		r.cancelled = append(r.cancelled, file.Path)
		r.mu.Unlock()
		return core.Metadata{}, ctx.Err()
	case <-gate:
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.fail[file.Path]; err != nil {
		return core.Metadata{}, err
	}
	return r.values[file.Path], nil
}

func (r *gatedReader) awaitEntered(t *testing.T, count int) []string {
	t.Helper()
	var paths []string
	for len(paths) < count {
		select {
		case p := <-r.entered:
			paths = append(paths, p)
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for %d metadata reads (got %v)", count, paths)
		}
	}
	return paths
}

type updateRecorder struct {
	updates chan core.MetadataUpdate
	stop    func()
}

func recordUpdates(explorer *core.Explorer) *updateRecorder {
	recorder := &updateRecorder{updates: make(chan core.MetadataUpdate, 1024)}
	recorder.stop = explorer.OnMetadataChanged(func(update core.MetadataUpdate) {
		recorder.updates <- update
	})
	return recorder
}

// untilDone collects updates up to and including the listing's Done update.
func (r *updateRecorder) untilDone(t *testing.T) []core.MetadataUpdate {
	t.Helper()
	var got []core.MetadataUpdate
	for {
		select {
		case update := <-r.updates:
			got = append(got, update)
			if update.Done {
				return got
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for the Done update (got %d updates)", len(got))
		}
	}
}

func waitMetadata(t *testing.T, explorer *core.Explorer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := explorer.WaitForMetadata(ctx); err != nil {
		t.Fatalf("WaitForMetadata: %v", err)
	}
}

func entryByName(t *testing.T, entries []core.Entry, name string) core.Entry {
	t.Helper()
	for _, entry := range entries {
		if entry.Name == name {
			return entry
		}
	}
	t.Fatalf("no Entry named %s in %v", name, entryNames(entries))
	return core.Entry{}
}

func TestNavigationReturnsFileFieldsBeforePhotoMetadataArrives(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{"/p": {
		{Name: "good.jpg", Path: "/p/good.jpg", Size: 10},
		{Name: "bad.jpg", Path: "/p/bad.jpg", Size: 10},
		{Name: "notes.txt", Path: "/p/notes.txt", Size: 10},
		{Name: "album", Path: "/p/album", IsFolder: true},
	}}}
	reader := newGatedReader()
	reader.values["/p/good.jpg"] = core.Metadata{Camera: "Canon EOS R6"}
	reader.fail["/p/bad.jpg"] = errors.New("corrupt image")
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(2))
	recorder := recordUpdates(explorer)
	defer recorder.stop()

	entries, err := explorer.Open(context.Background(), "/p")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, entry := range entries {
		if entry.Metadata.HasPhotoValues() || entry.IsPhotoFolder {
			t.Errorf("%s: Open returned Photo metadata before it was read: %+v", entry.Name, entry)
		}
	}
	if got := entryByName(t, entries, "good.jpg").Metadata.Size; got != 10 {
		t.Errorf("file fields missing from the first listing: Size %d", got)
	}
	if explorer.CurrentProfile() != core.RegularFolderProfile || explorer.Status() != "" {
		t.Errorf("before metadata: profile %v status %q, want Regular Folder and no status", explorer.CurrentProfile(), explorer.Status())
	}

	reader.awaitEntered(t, 2)
	reader.release("/p/good.jpg", "/p/bad.jpg")
	updates := recorder.untilDone(t)

	profileChanges := 0
	var changed []string
	for _, update := range updates {
		if update.Folder != "/p" {
			t.Errorf("update for Folder %q, want /p", update.Folder)
		}
		if update.ProfileChanged {
			profileChanges++
		}
		changed = append(changed, update.Changed...)
	}
	if profileChanges != 1 {
		t.Errorf("profile-change notifications: got %d, want exactly 1", profileChanges)
	}
	if !slices.Contains(changed, "/p/good.jpg") || !slices.Contains(changed, "/p/album") {
		t.Errorf("changed Paths %v should include the read Photo and the reclassified Folder", changed)
	}
	last := updates[len(updates)-1]
	if last.Status != "Couldn't read photo details for 1 file" {
		t.Errorf("final update status %q should summarise the one failure", last.Status)
	}
	var logged []string
	for _, update := range updates {
		logged = append(logged, update.Problems...)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "bad.jpg") || !strings.Contains(logged[0], "corrupt image") {
		t.Errorf("update Problems %q should carry bad.jpg's failure exactly once", logged)
	}
	if got := entryByName(t, last.Entries, "good.jpg").Metadata.Camera; got != "Canon EOS R6" {
		t.Errorf("final update Camera: got %q", got)
	}
	if !entryByName(t, last.Entries, "album").IsPhotoFolder {
		t.Error("child Folder should be marked once the Folder is a Photo Folder")
	}
	if explorer.CurrentProfile() != core.PhotoFolderProfile || !explorer.IsPhotoFolder() {
		t.Errorf("after metadata: profile %v, want Photo Folder", explorer.CurrentProfile())
	}
	if got := explorer.MetadataProblems(); len(got) != 1 || !strings.Contains(got[0], "bad.jpg") {
		t.Errorf("MetadataProblems after metadata: %q", got)
	}
	if got := entryByName(t, explorer.Entries(), "good.jpg").Metadata.Camera; got != "Canon EOS R6" {
		t.Errorf("Entries after metadata: Camera %q", got)
	}
}

func TestMetadataArrivesInBatchesFromBoundedWorkers(t *testing.T) {
	var infos []core.FileInfo
	reader := newGatedReader()
	var paths []string
	for i := range 12 {
		name := string(rune('a'+i)) + ".jpg"
		p := "/p/" + name
		infos = append(infos, core.FileInfo{Name: name, Path: p, Size: int64(i)})
		reader.values[p] = core.Metadata{ISO: 100 + i}
		paths = append(paths, p)
	}
	files := &testFS{listings: map[string][]core.FileInfo{"/p": infos}}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(3))
	recorder := recordUpdates(explorer)
	defer recorder.stop()

	if _, err := explorer.Open(context.Background(), "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	reader.awaitEntered(t, 3)
	reader.release(paths...)
	updates := recorder.untilDone(t)

	reader.mu.Lock()
	maxActive := reader.maxActive
	reader.mu.Unlock()
	if maxActive > 3 {
		t.Errorf("concurrent metadata reads: got %d, want at most 3", maxActive)
	}
	seen := make(map[string]bool)
	for _, update := range updates {
		for _, p := range update.Changed {
			seen[p] = true
		}
	}
	for _, p := range paths {
		if !seen[p] {
			t.Errorf("%s never reported as changed", p)
		}
	}
	for _, entry := range updates[len(updates)-1].Entries {
		if entry.Metadata.ISO == 0 {
			t.Errorf("%s: ISO missing from the final update", entry.Name)
		}
	}
}

func TestNavigatingAwayCancelsMetadataAndDropsStaleResults(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/a": {
			{Name: "one.jpg", Path: "/a/one.jpg"},
			{Name: "two.jpg", Path: "/a/two.jpg"},
			{Name: "three.jpg", Path: "/a/three.jpg"},
		},
		"/b": {{Name: "notes.txt", Path: "/b/notes.txt"}},
	}}
	reader := newGatedReader()
	for _, p := range []string{"/a/one.jpg", "/a/two.jpg", "/a/three.jpg"} {
		reader.values[p] = core.Metadata{Camera: "Canon EOS R6"}
	}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(1))
	recorder := recordUpdates(explorer)
	defer recorder.stop()
	ctx := context.Background()

	if _, err := explorer.Open(ctx, "/a"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	reader.awaitEntered(t, 1)
	if _, err := explorer.Navigate(ctx, "/b"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	waitMetadata(t, explorer)

	reader.mu.Lock()
	calls, cancelled := len(reader.calls), len(reader.cancelled)
	reader.mu.Unlock()
	if cancelled != 1 {
		t.Errorf("in-flight reads cancelled: got %d, want 1", cancelled)
	}
	if calls != 1 {
		t.Errorf("queued reads should not start after navigating away: got %d calls", calls)
	}
	select {
	case update := <-recorder.updates:
		t.Errorf("stale update reached listeners: %+v", update)
	default:
	}
	if explorer.CurrentProfile() != core.RegularFolderProfile || explorer.Status() != "" {
		t.Errorf("stale metadata changed /b: profile %v status %q", explorer.CurrentProfile(), explorer.Status())
	}
}

func TestSortByMetadataFieldStaysCorrectAsValuesArrive(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{"/p": {
		{Name: "a.jpg", Path: "/p/a.jpg"},
		{Name: "b.jpg", Path: "/p/b.jpg"},
		{Name: "c.jpg", Path: "/p/c.jpg"},
	}}}
	reader := newGatedReader()
	reader.values["/p/a.jpg"] = core.Metadata{ISO: 800}
	reader.values["/p/b.jpg"] = core.Metadata{ISO: 100}
	reader.values["/p/c.jpg"] = core.Metadata{ISO: 400}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(3))
	if err := explorer.ClickFieldHeader(context.Background(), core.ISOField); err != nil {
		t.Fatalf("ClickFieldHeader: %v", err)
	}
	recorder := recordUpdates(explorer)
	defer recorder.stop()

	entries, err := explorer.Open(context.Background(), "/p")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := entryNames(entries); !slices.Equal(got, []string{"a.jpg", "b.jpg", "c.jpg"}) {
		t.Fatalf("before metadata (all ISO blank): got %v", got)
	}
	explorer.SetSelection([]string{"/p/a.jpg"})
	reader.awaitEntered(t, 3)

	reader.release("/p/a.jpg")
	waitForEntries(t, recorder, func(entries []core.Entry) bool {
		return entryByName(t, entries, "a.jpg").Metadata.ISO == 800
	})
	if got := entryNames(explorer.Entries()); !slices.Equal(got, []string{"a.jpg", "b.jpg", "c.jpg"}) {
		t.Errorf("after a.jpg arrives (others blank sort last): got %v", got)
	}

	reader.release("/p/b.jpg", "/p/c.jpg")
	recorder.untilDone(t)
	if got := entryNames(explorer.Entries()); !slices.Equal(got, []string{"b.jpg", "c.jpg", "a.jpg"}) {
		t.Errorf("after all ISO values arrive: got %v, want ascending ISO", got)
	}
	selection := explorer.Selection()
	if len(selection) != 1 || selection[0].Path != "/p/a.jpg" || selection[0].Metadata.ISO != 800 {
		t.Errorf("selection after re-sort: got %+v, want a.jpg with its metadata", selection)
	}
}

func waitForEntries(t *testing.T, recorder *updateRecorder, ready func([]core.Entry) bool) {
	t.Helper()
	for {
		select {
		case update := <-recorder.updates:
			if ready(update.Entries) {
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for a metadata update")
		}
	}
}

func TestRevisitAppliesCachedMetadataWithTheListing(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{"/p": {
		{Name: "good.jpg", Path: "/p/good.jpg", Size: 10},
	}}}
	reader := newGatedReader()
	reader.values["/p/good.jpg"] = core.Metadata{Camera: "Canon EOS R6"}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	reader.release("/p/good.jpg")
	waitMetadata(t, explorer)

	recorder := recordUpdates(explorer)
	defer recorder.stop()
	entries, err := explorer.Refresh(ctx)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if got := entries[0].Metadata.Camera; got != "Canon EOS R6" {
		t.Errorf("cached Camera on Refresh: got %q", got)
	}
	if explorer.CurrentProfile() != core.PhotoFolderProfile {
		t.Errorf("Refresh of a known Photo Folder should keep its profile, got %v", explorer.CurrentProfile())
	}
	waitMetadata(t, explorer)
	select {
	case update := <-recorder.updates:
		if update.ProfileChanged || len(update.Changed) != 0 {
			t.Errorf("fully cached listing published changes: %+v", update)
		}
	default:
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if len(reader.calls) != 1 {
		t.Errorf("reader calls: got %d, want 1 (second visit cached)", len(reader.calls))
	}
}
