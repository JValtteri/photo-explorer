package core_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// gatedPreviewer records when each render starts and waits on a per-Entry
// gate. It lets core tests observe cancellation and the worker bound without
// depending on timing guesses.
type gatedPreviewer struct {
	mu      sync.Mutex
	started chan string
	gates   map[string]chan struct{}
	active  atomic.Int32
	maxSeen atomic.Int32
}

func newGatedPreviewer() *gatedPreviewer {
	return &gatedPreviewer{
		started: make(chan string, 16),
		gates:   make(map[string]chan struct{}),
	}
}

func (p *gatedPreviewer) gate(name string) chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	channel, ok := p.gates[name]
	if !ok {
		channel = make(chan struct{})
		p.gates[name] = channel
	}
	return channel
}

func (p *gatedPreviewer) release(name string) {
	close(p.gate(name))
}

func (p *gatedPreviewer) Render(ctx context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	active := p.active.Add(1)
	defer p.active.Add(-1)
	for {
		seen := p.maxSeen.Load()
		if active <= seen || p.maxSeen.CompareAndSwap(seen, active) {
			break
		}
	}
	name := request.File.Name
	p.started <- name
	select {
	case <-p.gate(name):
	case <-ctx.Done():
		return core.PreviewImage{}, ctx.Err()
	}
	return core.PreviewImage{
		Data: []byte(name), MIMEType: "image/jpeg", Mode: request.RequestedMode(),
	}, nil
}

func previewEntry(name string) core.Entry {
	return core.Entry{Name: name, Path: "/photos/" + name, Kind: core.FileKind}
}

func awaitPreviewView(t *testing.T, results <-chan core.PreviewView) core.PreviewView {
	t.Helper()
	select {
	case view := <-results:
		return view
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for an async preview result")
		return core.PreviewView{}
	}
}

func awaitPreviewStart(t *testing.T, previewer *gatedPreviewer) string {
	t.Helper()
	select {
	case name := <-previewer.started:
		return name
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for preview work to start")
		return ""
	}
}

func TestAsyncPreviewCancelsStaleSelectionAndDeliversOnlyLatest(t *testing.T) {
	previewer := newGatedPreviewer()
	panel := core.NewPreviewPanel(previewer, nil, core.WithPreviewWorkers(2))
	results := make(chan core.PreviewView, 4)
	callback := func(view core.PreviewView) { results <- view }
	ctx := context.Background()

	panel.FocusAsync(ctx, previewEntry("old.CR3"), true, callback)
	if got := awaitPreviewStart(t, previewer); got != "old.CR3" {
		t.Fatalf("first preview start: got %q, want old.CR3", got)
	}
	panel.FocusAsync(ctx, previewEntry("new.CR3"), true, callback)
	if got := awaitPreviewStart(t, previewer); got != "new.CR3" {
		t.Fatalf("second preview start: got %q, want new.CR3", got)
	}
	previewer.release("new.CR3")

	view := awaitPreviewView(t, results)
	if view.Entry.Path != "/photos/new.CR3" {
		t.Errorf("delivered preview: got %q, want the newest Entry", view.Entry.Path)
	}
	select {
	case stale := <-results:
		t.Errorf("stale preview was delivered: %q", stale.Entry.Path)
	case <-time.After(100 * time.Millisecond):
	}
	if got := panel.View().Entry.Path; got != "/photos/new.CR3" {
		t.Errorf("committed preview: got %q, want the newest Entry", got)
	}
	previewer.release("old.CR3")
}

func TestAsyncPreviewBoundsConcurrentWorkers(t *testing.T) {
	previewer := newGatedPreviewer()
	pool := core.NewPreviewPool(1)
	firstPanel := core.NewPreviewPanel(previewer, nil, core.WithPreviewPool(pool))
	secondPanel := core.NewPreviewPanel(previewer, nil, core.WithPreviewPool(pool))
	results := make(chan core.PreviewView, 4)
	callback := func(view core.PreviewView) { results <- view }
	ctx := context.Background()

	firstPanel.FocusAsync(ctx, previewEntry("first.CR3"), true, callback)
	if got := awaitPreviewStart(t, previewer); got != "first.CR3" {
		t.Fatalf("first preview start: got %q", got)
	}
	secondPanel.FocusAsync(ctx, previewEntry("second.CR3"), true, callback)
	select {
	case name := <-previewer.started:
		t.Fatalf("second preview started before a worker was free: %q", name)
	case <-time.After(100 * time.Millisecond):
	}
	if got := previewer.maxSeen.Load(); got != 1 {
		t.Errorf("maximum concurrent renders: got %d, want 1", got)
	}

	previewer.release("first.CR3")
	if got := awaitPreviewStart(t, previewer); got != "second.CR3" {
		t.Fatalf("queued preview start: got %q", got)
	}
	previewer.release("second.CR3")
	awaitPreviewView(t, results)
	awaitPreviewView(t, results)
}

func TestCancelPreviewSuppressesPendingResult(t *testing.T) {
	previewer := newGatedPreviewer()
	panel := core.NewPreviewPanel(previewer, nil, core.WithPreviewWorkers(1))
	results := make(chan core.PreviewView, 4)
	panel.FocusAsync(context.Background(), previewEntry("cancelled.CR3"), true,
		func(view core.PreviewView) { results <- view })
	if got := awaitPreviewStart(t, previewer); got != "cancelled.CR3" {
		t.Fatalf("preview start: got %q", got)
	}
	panel.CancelPreview()
	previewer.release("cancelled.CR3")
	select {
	case view := <-results:
		t.Errorf("cancelled preview was delivered: %q", view.Entry.Path)
	case <-time.After(100 * time.Millisecond):
	}
	if view := panel.View(); len(view.Image.Data) != 0 || view.Entry.Path != "" {
		t.Errorf("cancelled preview was committed to the panel: %+v", view)
	}
}
