package metadata_test

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// recordingFS is a filesystem-port fake for adapter tests. It proves the
// metadata adapter reads only through the injected port.
type recordingFS struct {
	data  map[string][]byte
	infos map[string]core.FileInfo
	opens int
}

func (f *recordingFS) List(context.Context, string) ([]core.FileInfo, error) { return nil, nil }

func (f *recordingFS) Stat(_ context.Context, p string) (core.FileInfo, error) {
	info, ok := f.infos[p]
	if !ok {
		return core.FileInfo{}, io.ErrUnexpectedEOF
	}
	return info, nil
}

func (f *recordingFS) Open(_ context.Context, p string) (io.ReadCloser, error) {
	f.opens++
	data, ok := f.data[p]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *recordingFS) Mkdir(context.Context, string, string) error          { return nil }
func (f *recordingFS) Create(context.Context, string, string) error         { return nil }
func (f *recordingFS) Rename(context.Context, string, string) error         { return nil }
func (f *recordingFS) Copy(context.Context, []string, string) error         { return nil }
func (f *recordingFS) Move(context.Context, []string, string) error         { return nil }
func (f *recordingFS) TrashAvailable(context.Context, string) (bool, error) { return true, nil }
func (f *recordingFS) Trash(context.Context, []string) error                { return nil }
func (f *recordingFS) Delete(context.Context, string) error                 { return nil }

func (f *recordingFS) info(name string, data []byte) core.FileInfo {
	return core.FileInfo{
		Name: name, Path: name, Size: int64(len(data)), Modified: time.Unix(1, 0).UTC(),
	}
}
