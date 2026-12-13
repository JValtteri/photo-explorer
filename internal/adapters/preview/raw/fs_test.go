package raw_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview/raw"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

type rawPortFS struct {
	data  []byte
	opens int
}

func (f *rawPortFS) List(context.Context, string) ([]core.FileInfo, error) { return nil, nil }
func (f *rawPortFS) Stat(_ context.Context, p string) (core.FileInfo, error) {
	return core.FileInfo{Name: p, Path: p, Size: int64(len(f.data))}, nil
}
func (f *rawPortFS) Open(_ context.Context, _ string) (io.ReadCloser, error) {
	f.opens++
	return io.NopCloser(bytes.NewReader(f.data)), nil
}
func (f *rawPortFS) OpenRandom(_ context.Context, _ string) (core.RandomReader, error) {
	f.opens++
	return nopCloseFile{bytes.NewReader(f.data)}, nil
}

type nopCloseFile struct{ *bytes.Reader }

func (nopCloseFile) Close() error { return nil }

func (f *rawPortFS) Mkdir(context.Context, string, string) error          { return nil }
func (f *rawPortFS) Create(context.Context, string, string) error         { return nil }
func (f *rawPortFS) Rename(context.Context, string, string) error         { return nil }
func (f *rawPortFS) Copy(context.Context, []string, string) error         { return nil }
func (f *rawPortFS) Move(context.Context, []string, string) error         { return nil }
func (f *rawPortFS) TrashAvailable(context.Context, string) (bool, error) { return true, nil }
func (f *rawPortFS) Trash(context.Context, []string) error                { return nil }
func (f *rawPortFS) Delete(context.Context, string) error                 { return nil }

func TestRAWDeveloperReadsThroughFileSystemPort(t *testing.T) {
	data, err := os.ReadFile(rawFixture)
	if err != nil {
		t.Fatalf("read RAW fixture: %v", err)
	}
	files := &rawPortFS{data: data}
	got, err := raw.New(files).Render(context.Background(), core.PreviewRequest{
		File: core.FileInfo{Name: "RAW.CR3", Path: "RAW.CR3", Size: int64(len(data))},
		Mode: core.PreviewDeveloped,
	})
	if errors.Is(err, preview.ErrDevelopmentUnavailable) {
		t.Skipf("LibRaw developer unavailable in this build: %v", err)
	}
	if err != nil {
		t.Fatalf("develop through FileSystem port: %v", err)
	}
	if len(got.Data) == 0 {
		t.Fatal("developed preview has no image bytes")
	}
	if files.opens != 1 {
		t.Errorf("RAW opens: got %d, want 1 through the FileSystem port", files.opens)
	}
}
