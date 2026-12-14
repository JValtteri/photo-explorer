package ui

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// listingFS serves fixed listings; the shell under test never reaches the
// other FileSystem methods.
type listingFS struct {
	core.FileSystem
	listings map[string][]core.FileInfo
}

func (f listingFS) List(_ context.Context, folder string) ([]core.FileInfo, error) {
	return f.listings[folder], nil
}

type gatedReader struct {
	release chan struct{}
	iso     map[string]int
}

func (r gatedReader) Read(ctx context.Context, file core.FileInfo) (core.Metadata, error) {
	select {
	case <-ctx.Done():
		return core.Metadata{}, ctx.Err()
	case <-r.release:
	}
	return core.Metadata{ISO: r.iso[file.Path]}, nil
}

func TestShellUpdatesRowsInPlaceAsMetadataArrives(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	ctx := context.Background()

	files := listingFS{listings: map[string][]core.FileInfo{"/p": {
		{Name: "a.jpg", Path: "/p/a.jpg"},
		{Name: "b.jpg", Path: "/p/b.jpg"},
		{Name: "c.jpg", Path: "/p/c.jpg"},
	}}}
	reader := gatedReader{release: make(chan struct{}), iso: map[string]int{"/p/a.jpg": 800, "/p/b.jpg": 100, "/p/c.jpg": 400}}
	explorer, err := core.NewExplorer(ctx, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(2))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ISOField); err != nil {
		t.Fatalf("ClickFieldHeader: %v", err)
	}
	shell, err := NewShell(ctx, explorer, "/p")
	if err != nil {
		t.Fatalf("NewShell: %v", err)
	}
	if got := entryPaths(shell.entries); !slices.Equal(got, []string{"/p/a.jpg", "/p/b.jpg", "/p/c.jpg"}) {
		t.Fatalf("rows before metadata: %v", got)
	}
	if slices.Contains(shell.fields, core.ISOField) {
		t.Fatalf("Regular Folder columns expected before metadata, got %v", shell.fields)
	}
	// The preview renders on a core goroutine and hands its result to
	// fyne.Do. Fyne's test driver runs that callback inline on the calling
	// goroutine instead of queueing it on an event loop, so the gate passes
	// each result to the test goroutine, which stands in for the Fyne thread
	// and applies it there. Results arriving after the test are dropped.
	type pendingPreview struct {
		view  core.PreviewView
		apply func()
	}
	previews := make(chan pendingPreview, 64)
	var previewMu sync.Mutex
	finished := false
	shell.previewGate = func(view core.PreviewView, apply func()) {
		previewMu.Lock()
		defer previewMu.Unlock()
		if finished {
			return
		}
		previews <- pendingPreview{view: view, apply: apply}
	}
	defer func() {
		previewMu.Lock()
		finished = true
		previewMu.Unlock()
	}()
	shell.table.Select(widget.TableCellID{Row: 0, Col: 0})

	close(reader.release)
	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := explorer.WaitForMetadata(waitCtx); err != nil {
		t.Fatalf("WaitForMetadata: %v", err)
	}
	for settled := false; !settled; {
		select {
		case preview := <-previews:
			preview.apply()
			settled = preview.view.PhotoFolder && preview.view.Entry.Metadata.ISO == 800
		case <-waitCtx.Done():
			t.Fatal("preview never showed a.jpg with its metadata")
		}
	}

	if got := entryPaths(shell.entries); !slices.Equal(got, []string{"/p/b.jpg", "/p/c.jpg", "/p/a.jpg"}) {
		t.Errorf("rows after metadata: got %v, want sorted by ISO", got)
	}
	if shell.entries[2].Metadata.ISO != 800 {
		t.Errorf("a.jpg ISO not applied: %+v", shell.entries[2].Metadata)
	}
	if !shell.selectedRows[2] || len(shell.selectedRows) != 1 || shell.table.selectedRow != 2 {
		t.Errorf("selection did not follow a.jpg: rows %v focused %d", shell.selectedRows, shell.table.selectedRow)
	}
	if selection := explorer.Selection(); len(selection) != 1 || selection[0].Path != "/p/a.jpg" {
		t.Errorf("core selection: %+v", selection)
	}
	if !slices.Contains(shell.fields, core.ISOField) {
		t.Errorf("Photo Folder columns expected after metadata, got %v", shell.fields)
	}
}

func entryPaths(entries []core.Entry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}
