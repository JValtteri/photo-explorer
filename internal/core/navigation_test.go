package core_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestExplorerOpenBuildsBreadcrumbsAndShowsEntries(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/photos/holiday": {{Name: "Raw.CR2", Path: "/photos/holiday/Raw.CR2", Size: 4096}},
	}}
	explorer := mustExplorer(t, files)

	entries, err := explorer.Open(context.Background(), "/photos/holiday")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)
	entries = explorer.Entries()
	if len(entries) != 1 || entries[0].Name != "Raw.CR2" {
		t.Fatalf("Open entries: %#v", entries)
	}

	wantCrumbs := []core.Breadcrumb{
		{Name: "/", Path: "/"},
		{Name: "photos", Path: "/photos"},
		{Name: "holiday", Path: "/photos/holiday"},
	}
	if got := explorer.Breadcrumbs(); !reflect.DeepEqual(got, wantCrumbs) {
		t.Fatalf("Breadcrumbs:\n got: %#v\nwant: %#v", got, wantCrumbs)
	}
	if got := explorer.CurrentFolder(); got != "/photos/holiday" {
		t.Fatalf("CurrentFolder: got %q", got)
	}
	if explorer.CanBack() || explorer.CanForward() || !explorer.CanUp() {
		t.Fatalf("history state: back=%v forward=%v up=%v", explorer.CanBack(), explorer.CanForward(), explorer.CanUp())
	}
}

func TestExplorerChildFoldersListsOnlyFoldersAndCanBeSelected(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/photos": {
			{Name: "notes.txt", Path: "/photos/notes.txt"},
			{Name: "B", Path: "/photos/B", IsFolder: true},
			{Name: "a", Path: "/photos/a", IsFolder: true},
		},
		"/photos/a": {{Name: "nested.txt", Path: "/photos/a/nested.txt"}},
	}}
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)

	nodes, err := explorer.ChildFolders(ctx, "/photos")
	if err != nil {
		t.Fatalf("ChildFolders: %v", err)
	}
	want := []core.ChildFolder{
		{Name: "a", Path: "/photos/a"},
		{Name: "B", Path: "/photos/B"},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Fatalf("ChildFolders:\n got: %#v\nwant: %#v", nodes, want)
	}

	entries, err := explorer.Navigate(ctx, nodes[0].Path)
	if err != nil {
		t.Fatalf("Navigate to tree Folder: %v", err)
	}
	if got := explorer.CurrentFolder(); got != "/photos/a" {
		t.Errorf("CurrentFolder = %q, want /photos/a", got)
	}
	if len(entries) != 1 || entries[0].Name != "nested.txt" {
		t.Errorf("detail Entries after tree selection: %#v", entries)
	}
}

func TestExplorerChildFoldersHasNoMetadataStatusOrProfileSideEffects(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/photos": {
			{Name: "holiday.jpg", Path: "/photos/holiday.jpg"},
			{Name: "album", Path: "/photos/album", IsFolder: true},
		},
		"/other": {
			{Name: "broken.jpg", Path: "/other/broken.jpg"},
			{Name: "Zeta", Path: "/other/Zeta", IsFolder: true},
			{Name: "alpha", Path: "/other/alpha", IsFolder: true},
		},
	}}
	reader := &fakeMetadataReader{out: core.Metadata{Camera: "Canon EOS R6"}}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader))
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/photos"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)
	if got := explorer.CurrentProfile(); got != core.PhotoFolderProfile {
		t.Fatalf("CurrentProfile after Open = %v, want Photo Folder", got)
	}
	status := explorer.Status()

	// Any metadata read from here on would fail and change the status.
	reader.calls = nil
	reader.out = core.Metadata{}
	reader.err = errors.New("unreadable")

	nodes, err := explorer.ChildFolders(ctx, "/other")
	if err != nil {
		t.Fatalf("ChildFolders: %v", err)
	}
	want := []core.ChildFolder{
		{Name: "alpha", Path: "/other/alpha"},
		{Name: "Zeta", Path: "/other/Zeta"},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Fatalf("ChildFolders:\n got: %#v\nwant: %#v", nodes, want)
	}
	if len(reader.calls) != 0 {
		t.Errorf("metadata reads during ChildFolders: %v", reader.calls)
	}
	if got := explorer.Status(); got != status {
		t.Errorf("Status = %q, want unchanged %q", got, status)
	}
	if got := explorer.CurrentProfile(); got != core.PhotoFolderProfile {
		t.Errorf("CurrentProfile = %v, want Photo Folder unchanged", got)
	}
	if !explorer.IsPhotoFolder() {
		t.Errorf("IsPhotoFolder = false, want true unchanged")
	}
}

func TestExplorerNavigateBackForwardAndUpUpdateEntriesAndHistory(t *testing.T) {
	files := &testFS{listings: map[string][]core.FileInfo{
		"/":                   {{Name: "photos", Path: "/photos", IsFolder: true}},
		"/photos":             {{Name: "holiday", Path: "/photos/holiday", IsFolder: true}},
		"/photos/holiday":     {{Name: "raw", Path: "/photos/holiday/raw", IsFolder: true}},
		"/photos/holiday/raw": {{Name: "Raw.CR2", Path: "/photos/holiday/raw/Raw.CR2"}},
	}}
	explorer := mustExplorer(t, files)
	ctx := context.Background()

	if _, err := explorer.Back(ctx); !errors.Is(err, core.ErrNoBack) {
		t.Fatalf("Back before any history: got %v, want ErrNoBack", err)
	}
	if _, err := explorer.Open(ctx, "/photos/holiday"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)

	steps := []struct {
		name       string
		action     func() ([]core.Entry, error)
		wantFolder string
		wantName   string
		wantBack   bool
		wantFwd    bool
	}{
		{
			name:       "breadcrumb to parent",
			action:     func() ([]core.Entry, error) { return explorer.Navigate(ctx, "/photos") },
			wantFolder: "/photos",
			wantName:   "holiday",
			wantBack:   true,
		},
		{
			name:       "tree selection to child",
			action:     func() ([]core.Entry, error) { return explorer.Navigate(ctx, "/photos/holiday/raw") },
			wantFolder: "/photos/holiday/raw",
			wantName:   "Raw.CR2",
			wantBack:   true,
		},
		{
			name:       "back",
			action:     func() ([]core.Entry, error) { return explorer.Back(ctx) },
			wantFolder: "/photos",
			wantName:   "holiday",
			wantBack:   true,
			wantFwd:    true,
		},
		{
			name:       "back again",
			action:     func() ([]core.Entry, error) { return explorer.Back(ctx) },
			wantFolder: "/photos/holiday",
			wantName:   "raw",
			wantFwd:    true,
		},
		{
			name:       "forward",
			action:     func() ([]core.Entry, error) { return explorer.Forward(ctx) },
			wantFolder: "/photos",
			wantName:   "holiday",
			wantBack:   true,
			wantFwd:    true,
		},
		{
			name:       "up to root clears forward history",
			action:     func() ([]core.Entry, error) { return explorer.Up(ctx) },
			wantFolder: "/",
			wantName:   "photos",
			wantBack:   true,
		},
	}
	for _, step := range steps {
		entries, err := step.action()
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := explorer.CurrentFolder(); got != step.wantFolder {
			t.Errorf("%s: CurrentFolder = %q, want %q", step.name, got, step.wantFolder)
		}
		if len(entries) != 1 || entries[0].Name != step.wantName {
			t.Errorf("%s: entries = %#v, want a single %q", step.name, entries, step.wantName)
		}
		if got := explorer.CanBack(); got != step.wantBack {
			t.Errorf("%s: CanBack = %v, want %v", step.name, got, step.wantBack)
		}
		if got := explorer.CanForward(); got != step.wantFwd {
			t.Errorf("%s: CanForward = %v, want %v", step.name, got, step.wantFwd)
		}
	}
	if explorer.CanUp() {
		t.Error("CanUp at root = true, want false")
	}
	if _, err := explorer.Up(ctx); !errors.Is(err, core.ErrNoParent) {
		t.Errorf("Up at root: got %v, want ErrNoParent", err)
	}
	if _, err := explorer.Forward(ctx); !errors.Is(err, core.ErrNoForward) {
		t.Errorf("Forward without history: got %v, want ErrNoForward", err)
	}
	if got := explorer.Entries(); len(got) != 1 || got[0].Name != "photos" {
		t.Errorf("Entries after failed navigation: %#v", got)
	}
}

func TestExplorerNavigationCancelsListingForPreviousFolder(t *testing.T) {
	files := &testFS{
		listings: map[string][]core.FileInfo{
			"/start": {{Name: "start.txt", Path: "/start/start.txt"}},
			"/other": {{Name: "other.txt", Path: "/other/other.txt"}},
			"/slow":  {{Name: "slow.txt", Path: "/slow/slow.txt"}},
		},
		blockFolder: "/slow",
		started:     make(chan string, 1),
		cancelled:   make(chan string, 1),
	}
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/start"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)

	slowDone := make(chan error, 1)
	go func() {
		_, err := explorer.Navigate(ctx, "/slow")
		slowDone <- err
	}()
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("listing of /slow did not start")
	}

	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}
	select {
	case err := <-slowDone:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled listing error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("listing of /slow was not cancelled by navigation away")
	}
	select {
	case folder := <-files.cancelled:
		if folder != "/slow" {
			t.Errorf("cancelled listing folder = %q, want /slow", folder)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FileSystem did not observe cancellation of /slow")
	}
	if got := explorer.CurrentFolder(); got != "/other" {
		t.Errorf("CurrentFolder = %q, want /other", got)
	}
}

func TestExplorerNavigationDiscardsStaleListingFromPreviousFolder(t *testing.T) {
	files := &testFS{
		listings: map[string][]core.FileInfo{
			"/start": {{Name: "start.txt", Path: "/start/start.txt"}},
			"/other": {{Name: "other.txt", Path: "/other/other.txt"}},
			"/slow":  {{Name: "slow.txt", Path: "/slow/slow.txt"}},
		},
		blockFolder:  "/slow",
		started:      make(chan string, 1),
		release:      make(chan struct{}),
		ignoreCancel: true,
	}
	explorer := mustExplorer(t, files)
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/start"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)

	slowDone := make(chan error, 1)
	go func() {
		_, err := explorer.Navigate(ctx, "/slow")
		slowDone <- err
	}()
	select {
	case <-files.started:
	case <-time.After(2 * time.Second):
		t.Fatal("listing of /slow did not start")
	}

	if _, err := explorer.Navigate(ctx, "/other"); err != nil {
		t.Fatalf("Navigate away: %v", err)
	}
	close(files.release)
	select {
	case err := <-slowDone:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("superseded listing error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stale listing did not finish")
	}
	if got := explorer.CurrentFolder(); got != "/other" {
		t.Errorf("CurrentFolder = %q, want /other", got)
	}
	if got := explorer.Entries(); len(got) != 1 || got[0].Name != "other.txt" {
		t.Errorf("Entries after stale listing: %#v", got)
	}
}
