package localfs_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestLocalFileSystemListsFixtureEntries(t *testing.T) {
	folder := "testdata/fixture"
	infos, err := localfs.New().List(context.Background(), folder)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	got := make(map[string]core.FileInfo, len(infos))
	for _, info := range infos {
		got[info.Name] = info
	}
	wantSizes := map[string]int64{
		"holiday.jpg": 9,
		"noext":       7,
		"notes.txt":   5,
		"Raw.CR2":     3,
	}
	for name, wantSize := range wantSizes {
		info, ok := got[name]
		if !ok {
			t.Fatalf("fixture is missing %q; got %v", name, got)
		}
		if info.IsFolder || info.Size != wantSize {
			t.Errorf("%s: got folder=%v size=%d, want folder=false size=%d", name, info.IsFolder, info.Size, wantSize)
		}
		if wantPath := filepath.Join(folder, name); info.Path != wantPath {
			t.Errorf("%s: got path %q, want %q", name, info.Path, wantPath)
		}
	}
	sub, ok := got["sub"]
	if !ok || !sub.IsFolder {
		t.Fatalf("fixture is missing Folder sub; got %v", got)
	}
	if sub.Path != filepath.Join(folder, "sub") {
		t.Errorf("sub path: got %q, want %q", sub.Path, filepath.Join(folder, "sub"))
	}
	if len(got) != len(wantSizes)+1 {
		t.Errorf("got %d Entries, want %d", len(got), len(wantSizes)+1)
	}
}

func TestLocalFileSystemStatsAndOpensFixtureFiles(t *testing.T) {
	fs := localfs.New()
	ctx := context.Background()
	location := filepath.Join("testdata", "fixture", "notes.txt")

	info, err := fs.Stat(ctx, location)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Path != location || info.Name != "notes.txt" || info.Size != 5 || info.IsFolder {
		t.Errorf("Stat returned %+v, want notes.txt File of 5 bytes", info)
	}
	if info.Modified.IsZero() {
		t.Error("Stat left Modified blank")
	}

	reader, err := fs.Open(ctx, location)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read opened File: %v", err)
	}
	if !bytes.Equal(data, []byte("hello")) {
		t.Errorf("opened bytes: got %q, want %q", data, "hello")
	}
}

func TestLocalFileSystemReadsFixtureFileAtOffsets(t *testing.T) {
	fs := localfs.New()
	ctx := context.Background()
	location := filepath.Join("testdata", "fixture", "notes.txt")

	reader, err := fs.OpenRandom(ctx, location)
	if err != nil {
		t.Fatalf("OpenRandom: %v", err)
	}
	defer reader.Close()
	if reader.Size() != 5 {
		t.Errorf("Size: got %d, want 5", reader.Size())
	}
	got := make([]byte, 3)
	if _, err := reader.ReadAt(got, 2); err != nil {
		t.Fatalf("ReadAt: %v", err)
	}
	if string(got) != "llo" {
		t.Errorf("ReadAt(2): got %q, want %q", got, "llo")
	}
	if n, err := reader.ReadAt(make([]byte, 4), 3); n != 2 || !errors.Is(err, io.EOF) {
		t.Errorf("ReadAt past end: got %d, %v; want 2, io.EOF", n, err)
	}
}

func TestLocalFileSystemOpenRandomRejectsCancelledAndMissing(t *testing.T) {
	fs := localfs.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fs.OpenRandom(ctx, filepath.Join("testdata", "fixture", "notes.txt")); !errors.Is(err, context.Canceled) {
		t.Errorf("OpenRandom with cancelled context: got %v, want context.Canceled", err)
	}
	if _, err := fs.OpenRandom(context.Background(), filepath.Join("testdata", "fixture", "missing.raw")); err == nil {
		t.Error("OpenRandom of a missing File succeeded")
	}
	if _, err := fs.OpenRandom(context.Background(), filepath.Join("testdata", "fixture", "sub")); err == nil {
		t.Error("OpenRandom of a Folder succeeded")
	}
}

func TestExplorerListsFixtureAsVisibleEntries(t *testing.T) {
	explorer, err := core.NewExplorer(context.Background(), localfs.New())
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	entries, err := explorer.ListFolder(context.Background(), "testdata/fixture")
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}

	wantNames := []string{"sub", "holiday.jpg", "noext", "notes.txt", "Raw.CR2"}
	wantTypes := map[string]string{
		"sub":         "Folder",
		"holiday.jpg": "JPEG Photo",
		"noext":       "File",
		"notes.txt":   "Text File",
		"Raw.CR2":     "CR2 Photo",
	}
	if len(entries) != len(wantNames) {
		t.Fatalf("got %d Entries, want %d: %#v", len(entries), len(wantNames), entries)
	}
	for i, entry := range entries {
		if entry.Name != wantNames[i] {
			t.Errorf("entry %d: got Name %q, want %q", i, entry.Name, wantNames[i])
		}
		if entry.Type != wantTypes[entry.Name] {
			t.Errorf("%s: got Type %q, want %q", entry.Name, entry.Type, wantTypes[entry.Name])
		}
		if entry.SizeText == "" {
			t.Errorf("%s: SizeText is empty", entry.Name)
		}
	}
}
