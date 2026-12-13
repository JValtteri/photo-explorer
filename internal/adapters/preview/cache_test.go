package preview_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

type countingFS struct {
	data        map[string][]byte
	infos       map[string]core.FileInfo
	opens       int   // Open and OpenRandom calls
	randomOpens int   // OpenRandom calls only
	read        int64 // content bytes handed out, to prove partial reads
	stats       int
}

func (f *countingFS) List(context.Context, string) ([]core.FileInfo, error) { return nil, nil }

func (f *countingFS) Stat(_ context.Context, p string) (core.FileInfo, error) {
	f.stats++
	info, ok := f.infos[p]
	if !ok {
		return core.FileInfo{}, io.ErrUnexpectedEOF
	}
	return info, nil
}

func (f *countingFS) Open(_ context.Context, p string) (io.ReadCloser, error) {
	f.opens++
	data, ok := f.data[p]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *countingFS) OpenRandom(_ context.Context, p string) (core.RandomReader, error) {
	f.opens++
	f.randomOpens++
	data, ok := f.data[p]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return &countedFile{Reader: bytes.NewReader(data), fs: f}, nil
}

type countedFile struct {
	*bytes.Reader
	fs *countingFS
}

func (c *countedFile) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.Reader.ReadAt(p, off)
	c.fs.read += int64(n)
	return n, err
}

func (c *countedFile) Close() error { return nil }

func (f *countingFS) Mkdir(context.Context, string, string) error          { return nil }
func (f *countingFS) Create(context.Context, string, string) error         { return nil }
func (f *countingFS) Rename(context.Context, string, string) error         { return nil }
func (f *countingFS) Copy(context.Context, []string, string) error         { return nil }
func (f *countingFS) Move(context.Context, []string, string) error         { return nil }
func (f *countingFS) TrashAvailable(context.Context, string) (bool, error) { return true, nil }
func (f *countingFS) Trash(context.Context, []string) error                { return nil }
func (f *countingFS) Delete(context.Context, string) error                 { return nil }

func previewFixtureBytes(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "plain.jpg"))
	if err != nil {
		t.Fatalf("read preview fixture: %v", err)
	}
	return data
}

func cacheFixture(name string, data []byte) (*countingFS, core.FileInfo) {
	info := core.FileInfo{
		Name: name, Path: name, Size: int64(len(data)),
		Modified: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	files := &countingFS{
		data:  map[string][]byte{name: data},
		infos: map[string]core.FileInfo{name: info},
	}
	return files, info
}

func TestPreviewUsesFileSystemPortAndCachesUnchangedPhoto(t *testing.T) {
	data := previewFixtureBytes(t)
	files, info := cacheFixture("photo.jpg", data)
	adapter := preview.New(files)
	request := core.PreviewRequest{File: info, Mode: core.PreviewEmbedded}

	first, err := adapter.Render(context.Background(), request)
	if err != nil {
		t.Fatalf("first Render: %v", err)
	}
	second, err := adapter.Render(context.Background(), request)
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if files.opens != 1 {
		t.Errorf("Photo opens: got %d, want 1 (one read, one cache hit)", files.opens)
	}
	if files.randomOpens != 1 || files.read != int64(len(data)) {
		t.Errorf("random-access reads: got %d opens and %d bytes, want 1 and %d",
			files.randomOpens, files.read, len(data))
	}
	if files.stats != 2 {
		t.Errorf("Photo stats: got %d, want 2 (each render checks freshness)", files.stats)
	}
	if !bytes.Equal(first.Data, second.Data) {
		t.Error("cached preview changed between renders")
	}
}

func TestPreviewCacheInvalidatesOnSizeAndModification(t *testing.T) {
	data := previewFixtureBytes(t)
	files, info := cacheFixture("photo.jpg", data)
	adapter := preview.New(files)
	request := core.PreviewRequest{File: info, Mode: core.PreviewEmbedded}

	if _, err := adapter.Render(context.Background(), request); err != nil {
		t.Fatalf("initial Render: %v", err)
	}
	info.Modified = info.Modified.Add(time.Second)
	files.infos[info.Path] = info
	if _, err := adapter.Render(context.Background(), request); err != nil {
		t.Fatalf("Render after modification: %v", err)
	}
	if files.opens != 2 {
		t.Errorf("Photo opens after modification: got %d, want 2", files.opens)
	}
	info.Size++
	files.infos[info.Path] = info
	if _, err := adapter.Render(context.Background(), request); err != nil {
		t.Fatalf("Render after size change: %v", err)
	}
	if files.opens != 3 {
		t.Errorf("Photo opens after size change: got %d, want 3", files.opens)
	}
}

func TestPreviewCacheIsBoundedLRU(t *testing.T) {
	data := previewFixtureBytes(t)
	files := &countingFS{
		data:  map[string][]byte{},
		infos: map[string]core.FileInfo{},
	}
	requests := make(map[string]core.PreviewRequest)
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		info := core.FileInfo{Name: name, Path: name, Size: int64(len(data)), Modified: time.Unix(1, 0).UTC()}
		files.data[name] = data
		files.infos[name] = info
		requests[name] = core.PreviewRequest{File: info, Mode: core.PreviewEmbedded}
	}
	adapter := preview.New(files, preview.WithCacheEntries(2))
	ctx := context.Background()
	for _, name := range []string{"a.jpg", "b.jpg", "a.jpg", "c.jpg", "b.jpg"} {
		if _, err := adapter.Render(ctx, requests[name]); err != nil {
			t.Fatalf("Render %s: %v", name, err)
		}
	}
	if files.opens != 4 {
		t.Errorf("Photo opens with two-entry cache: got %d, want 4", files.opens)
	}
}
