package core_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestReadUpToReadsOnlyTheLimitThroughRandomAccess(t *testing.T) {
	content := bytes.Repeat([]byte("raw!"), 1024)
	fs := &testFS{contents: map[string][]byte{"/p/a.cr3": content}}

	reader, err := fs.OpenRandom(context.Background(), "/p/a.cr3")
	if err != nil {
		t.Fatalf("OpenRandom: %v", err)
	}
	defer reader.Close()
	if reader.Size() != int64(len(content)) {
		t.Fatalf("Size: got %d, want %d", reader.Size(), len(content))
	}

	data, err := core.ReadUpTo(reader, 100)
	if err != nil {
		t.Fatalf("ReadUpTo: %v", err)
	}
	if !bytes.Equal(data, content[:100]) {
		t.Errorf("ReadUpTo returned %d unexpected bytes", len(data))
	}
	if got := fs.bytesRead("/p/a.cr3"); got != 100 {
		t.Errorf("bytes read: got %d, want 100", got)
	}
}

func TestReadUpToReadsWholeFileUnderTheLimit(t *testing.T) {
	content := []byte("small photo")
	fs := &testFS{contents: map[string][]byte{"/p/a.jpg": content}}

	reader, err := fs.OpenRandom(context.Background(), "/p/a.jpg")
	if err != nil {
		t.Fatalf("OpenRandom: %v", err)
	}
	defer reader.Close()
	data, err := core.ReadUpTo(reader, 1<<20)
	if err != nil {
		t.Fatalf("ReadUpTo: %v", err)
	}
	if !bytes.Equal(data, content) {
		t.Errorf("ReadUpTo: got %q, want %q", data, content)
	}
}

func TestRandomReaderReadsAtAnOffset(t *testing.T) {
	fs := &testFS{contents: map[string][]byte{"/p/a.nef": []byte("headerPREVIEWtrailer")}}

	reader, err := fs.OpenRandom(context.Background(), "/p/a.nef")
	if err != nil {
		t.Fatalf("OpenRandom: %v", err)
	}
	defer reader.Close()
	got := make([]byte, 7)
	if _, err := reader.ReadAt(got, 6); err != nil {
		t.Fatalf("ReadAt: %v", err)
	}
	if string(got) != "PREVIEW" {
		t.Errorf("ReadAt: got %q, want PREVIEW", got)
	}
	if n := fs.bytesRead("/p/a.nef"); n != 7 {
		t.Errorf("bytes read: got %d, want 7", n)
	}
}
