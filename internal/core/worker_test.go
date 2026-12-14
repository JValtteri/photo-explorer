package core_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type metadataReaderFunc func(context.Context, core.FileInfo) (core.Metadata, error)

func (f metadataReaderFunc) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	return f(ctx, file)
}

func TestExplorerClassifiesPhotoFolderAndReportsUnreadablePhotoInStatus(t *testing.T) {
	files := &testFS{flat: []core.FileInfo{
		{Name: "good.jpg", Path: "/p/good.jpg", Size: 10},
		{Name: "bad.jpg", Path: "/p/bad.jpg", Size: 10},
		{Name: "notes.txt", Path: "/p/notes.txt", Size: 10},
		{Name: "album", Path: "/p/album", IsFolder: true},
	}}
	reader := metadataReaderFunc(func(_ context.Context, file core.FileInfo) (core.Metadata, error) {
		if file.Name == "bad.jpg" {
			return core.Metadata{}, errors.New("corrupt image")
		}
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	})
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(2))
	entries, err := explorer.ListFolder(context.Background(), "/p")
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	if !explorer.IsPhotoFolder() {
		t.Error("IsPhotoFolder: got false for a Folder with readable Photo metadata")
	}
	photoFolder := false
	for _, entry := range entries {
		if entry.Kind == core.FolderKind {
			photoFolder = entry.IsPhotoFolder
			continue
		}
		if entry.IsPhotoFolder {
			t.Errorf("File %s should not be marked as a Photo Folder", entry.Name)
		}
		if entry.Name == "bad.jpg" || entry.Name == "notes.txt" {
			if entry.Metadata.HasPhotoValues() {
				t.Errorf("%s should have blank Photo Metadata Fields", entry.Name)
			}
		}
	}
	if !photoFolder {
		t.Error("Folder should be a Photo Folder when one Photo yields metadata")
	}
	if got := explorer.Status(); got != "Couldn't read photo details for 1 file" {
		t.Errorf("Status: got %q, want a one-line summary", got)
	}
	if got := explorer.MetadataProblems(); len(got) != 1 || !strings.Contains(got[0], "bad.jpg") || !strings.Contains(got[0], "corrupt image") {
		t.Errorf("MetadataProblems: got %q, want the full text about bad.jpg", got)
	}

	plain := mustExplorer(t, files, core.WithMetadataReader(metadataReaderFunc(func(context.Context, core.FileInfo) (core.Metadata, error) {
		return core.Metadata{}, errors.New("corrupt image")
	})), core.WithMetadataWorkers(2))
	entries, err = plain.ListFolder(context.Background(), "/p")
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	if plain.IsPhotoFolder() {
		t.Error("IsPhotoFolder: got true for a Folder with no readable Photo metadata")
	}
	for _, entry := range entries {
		if entry.Kind == core.FolderKind && entry.IsPhotoFolder {
			t.Error("Folder without readable Photo metadata should be a Regular Folder")
		}
	}
}

type blockingMetadataReader struct {
	mu        sync.Mutex
	active    int
	maxActive int
	calls     int
	entered   chan struct{}
	release   chan struct{}
}

func (r *blockingMetadataReader) Read(ctx context.Context, _ core.FileInfo) (core.Metadata, error) {
	r.mu.Lock()
	r.calls++
	r.active++
	if r.active > r.maxActive {
		r.maxActive = r.active
	}
	r.mu.Unlock()
	select {
	case r.entered <- struct{}{}:
	default:
	}
	defer func() {
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return core.Metadata{}, ctx.Err()
	case <-r.release:
		return core.Metadata{Camera: "Canon EOS R6"}, nil
	}
}

func photoFiles(count int) []core.FileInfo {
	files := make([]core.FileInfo, count)
	for i := range files {
		files[i] = core.FileInfo{Name: string(rune('a'+i)) + ".jpg", Path: string(rune('a'+i)) + ".jpg", Size: int64(i + 1)}
	}
	return files
}

func awaitEntered(t *testing.T, entered <-chan struct{}, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for %d worker starts (got %d)", count, i)
		}
	}
}

func TestMetadataLoaderBoundsConcurrentWorkers(t *testing.T) {
	reader := &blockingMetadataReader{entered: make(chan struct{}, 16), release: make(chan struct{})}
	loader := core.NewMetadataLoader(reader, 2)
	done := make(chan struct{})
	go func() {
		loader.Load(context.Background(), photoFiles(8))
		close(done)
	}()
	awaitEntered(t, reader.entered, 2)
	reader.mu.Lock()
	active := reader.active
	reader.mu.Unlock()
	if active != 2 {
		t.Errorf("active readers: got %d, want 2", active)
	}
	close(reader.release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Load did not finish after workers were released")
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.maxActive > 2 {
		t.Errorf("max concurrent readers: got %d, want at most 2", reader.maxActive)
	}
	if reader.calls != 8 {
		t.Errorf("reader calls: got %d, want 8", reader.calls)
	}
}

func TestMetadataLoaderCancelsQueuedWork(t *testing.T) {
	reader := &blockingMetadataReader{entered: make(chan struct{}, 16), release: make(chan struct{})}
	loader := core.NewMetadataLoader(reader, 2)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []core.MetadataRead, 1)
	go func() { done <- loader.Load(ctx, photoFiles(8)) }()
	awaitEntered(t, reader.entered, 2)
	cancel()
	close(reader.release)
	select {
	case results := <-done:
		if len(results) != 8 {
			t.Fatalf("got %d results, want 8", len(results))
		}
		reader.mu.Lock()
		calls := reader.calls
		reader.mu.Unlock()
		for i, result := range results {
			if i >= calls && result.Err == nil {
				t.Errorf("result %d kept a value without a reader call after cancellation", i)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Load did not return after cancellation")
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.calls > 3 {
		t.Errorf("reader calls after cancellation: got %d, want at most 3", reader.calls)
	}

	cancelled := &fakeMetadataReader{}
	results := core.NewMetadataLoader(cancelled, 4).Load(ctx, photoFiles(3))
	if len(cancelled.calls) != 0 {
		t.Errorf("reader was called with an already cancelled context: %v", cancelled.calls)
	}
	for _, result := range results {
		if result.Err == nil {
			t.Error("cancelled Load returned a result without an error")
		}
	}
}

func TestMetadataLoaderCachesByPathSizeAndModified(t *testing.T) {
	reader := &countingReader{}
	loader := core.NewMetadataLoader(reader, 2)
	file := core.FileInfo{Name: "holiday.jpg", Path: "/p/holiday.jpg", Size: 100, Modified: time.Unix(1000, 0)}
	loader.Load(context.Background(), []core.FileInfo{file})
	loader.Load(context.Background(), []core.FileInfo{file})
	if reader.calls != 1 {
		t.Fatalf("unchanged File reads: got %d, want 1", reader.calls)
	}
	file.Size = 200
	loader.Load(context.Background(), []core.FileInfo{file})
	if reader.calls != 2 {
		t.Fatalf("changed Size reads: got %d, want 2", reader.calls)
	}
	file.Modified = time.Unix(2000, 0)
	loader.Load(context.Background(), []core.FileInfo{file})
	if reader.calls != 3 {
		t.Fatalf("changed Modified reads: got %d, want 3", reader.calls)
	}
}

type countingReader struct{ calls int }

func (r *countingReader) Read(context.Context, core.FileInfo) (core.Metadata, error) {
	r.calls++
	return core.Metadata{Camera: "Canon EOS R6"}, nil
}

// Photos without Photo metadata are not failures, and real failures are
// summarised in one line, with the full text kept for the log.
func TestStatusIgnoresMissingMetadataAndSummarisesReadErrors(t *testing.T) {
	files := &testFS{flat: []core.FileInfo{
		{Name: "shot.png", Path: "/p/shot.png", Size: 1},
		{Name: "plain.jpg", Path: "/p/plain.jpg", Size: 1},
		{Name: "bad1.jpg", Path: "/p/bad1.jpg", Size: 1},
		{Name: "bad2.jpg", Path: "/p/bad2.jpg", Size: 1},
	}}
	failing := map[string]bool{}
	reader := metadataReaderFunc(func(_ context.Context, file core.FileInfo) (core.Metadata, error) {
		if failing[file.Name] {
			return core.Metadata{}, errors.New("corrupt image\nsecond line")
		}
		return core.Metadata{}, fmt.Errorf("%s: %w", file.Name, core.ErrNoPhotoMetadata)
	})
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader))
	if _, err := explorer.ListFolder(context.Background(), "/p"); err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	if got := explorer.Status(); got != "" {
		t.Errorf("Status with only metadata-free Photos: %q, want none", got)
	}
	if got := explorer.MetadataProblems(); len(got) != 0 {
		t.Errorf("MetadataProblems: %q, want none", got)
	}

	failing["bad1.jpg"], failing["bad2.jpg"] = true, true
	explorer = mustExplorer(t, files, core.WithMetadataReader(reader))
	if _, err := explorer.ListFolder(context.Background(), "/p"); err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	if got := explorer.Status(); got != "Couldn't read photo details for 2 files" {
		t.Errorf("Status: %q, want a one-line summary of 2 files", got)
	}
	if got := explorer.MetadataProblems(); len(got) != 2 {
		t.Errorf("MetadataProblems: %q, want 2", got)
	}
}
