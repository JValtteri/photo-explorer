package gtkui

import (
	"container/list"
	"context"
	"sync"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"

	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Thumbnails in the grid (ticket 50). A Photo tile asks for its thumbnail
// when it is bound; a small pool of workers renders it through the preview
// port (embedded JPEG for RAW files, downscaled and oriented by the
// adapter) and decodes it into a texture off the main loop. Textures live in
// an LRU bounded by count and bytes. Unbinding a tile drops its request;
// leaving the Folder, switching location or switching to the list cancels
// every request.

const (
	// gridThumbSize is the tile image size in logical pixels; thumbEdge is
	// the decoded thumbnail's longest edge, enough for a scale-2 display.
	gridThumbSize = 96
	thumbEdge     = 2 * gridThumbSize

	thumbWorkers            = 3
	thumbCacheEntries       = 1024
	thumbCacheBytes   int64 = 48 << 20
)

// thumbKey names one version of a Photo, so a changed File is rendered
// again.
type thumbKey struct {
	path     string
	size     int64
	modified int64
}

func thumbKeyFor(e core.Entry) thumbKey {
	return thumbKey{path: e.Path, size: e.Size, modified: e.Metadata.Modified.UnixNano()}
}

// hasThumb reports whether an Entry's tile shows a thumbnail.
func hasThumb(e core.Entry) bool { return e.Kind == core.FileKind && core.IsPhotoName(e.Name) }

// thumbnails is the app's thumbnail state. The cache and the counters are
// main-loop only; the queue and the renderer are shared with workers.
type thumbnails struct {
	queue  *thumbQueue
	cache  *lru[thumbKey, *gdk.Texture] // nil value: the Photo has no thumbnail
	loaded int                          // textures delivered, for the smoke test

	mu       sync.Mutex
	renderer core.Previewer
}

func (a *app) newThumbnails() {
	a.thumbs.queue = newThumbQueue(thumbWorkers, a.loadThumb)
	a.thumbs.cache = newLRU[thumbKey, *gdk.Texture](thumbCacheEntries, thumbCacheBytes)
}

// setThumbFS points thumbnails at a new FileSystem. Paths of the old one
// mean nothing there, so pending loads and cached textures go.
func (a *app) setThumbFS(fs core.FileSystem) {
	t := &a.thumbs
	t.queue.cancelAll()
	t.cache.clear()
	// Textures are cached here, so the adapter's own cache of encoded
	// previews is kept to one entry.
	r := preview.New(fs, preview.WithMaxEdge(thumbEdge), preview.WithCacheEntries(1))
	t.mu.Lock()
	t.renderer = r
	t.mu.Unlock()
}

// thumbFor returns e's cached thumbnail, or nil while it loads (queuing it)
// or when it has none.
func (a *app) thumbFor(e core.Entry) *gdk.Texture {
	if !hasThumb(e) {
		return nil
	}
	key := thumbKeyFor(e)
	if tex, ok := a.thumbs.cache.get(key); ok {
		return tex
	}
	a.thumbs.queue.add(key, e)
	return nil
}

// loadThumb runs on a worker: render, decode, then deliver on the main loop.
func (a *app) loadThumb(ctx context.Context, job thumbJob) {
	a.thumbs.mu.Lock()
	r := a.thumbs.renderer
	a.thumbs.mu.Unlock()
	if r == nil {
		return
	}
	e := job.entry
	img, err := r.Render(ctx, core.PreviewRequest{File: core.FileInfo{
		Name: e.Name, Path: e.Path, Size: e.Size, Modified: e.Metadata.Modified,
	}})
	var tex *gdk.Texture
	if err == nil {
		tex = texture(img)
	}
	if ctx.Err() != nil {
		return // dropped: not cached, so it loads again when bound again
	}
	glib.IdleAdd(func() { a.thumbLoaded(job, tex) })
}

// thumbLoaded caches a delivered thumbnail and shows it on its tile. A
// result from before a cancelAll is stale and dropped.
func (a *app) thumbLoaded(job thumbJob, tex *gdk.Texture) {
	t := &a.thumbs
	if !t.queue.current(job.gen) {
		return
	}
	var size int64
	if tex != nil {
		size = int64(tex.Width()) * int64(tex.Height()) * 4
		t.loaded++
	}
	t.cache.put(job.key, tex, size)
	for _, tl := range a.tiles {
		if tl.path == job.key.path {
			a.bindTile(tl)
		}
	}
}

// thumbJob is one queued thumbnail.
type thumbJob struct {
	key   thumbKey
	entry core.Entry
	gen   uint64
}

type thumbRun struct {
	cancel context.CancelFunc
	gen    uint64
}

// thumbQueue runs jobs first in, first out on at most workers goroutines,
// at most one per path at a time. It is safe for concurrent use.
type thumbQueue struct {
	workers int
	load    func(context.Context, thumbJob)

	mu      sync.Mutex
	gen     uint64
	pending []thumbJob
	running map[string]*thumbRun
	active  int
}

func newThumbQueue(workers int, load func(context.Context, thumbJob)) *thumbQueue {
	return &thumbQueue{workers: max(1, workers), load: load, running: map[string]*thumbRun{}}
}

// add queues a load of key unless that path is already queued or loading
// in the current generation.
func (q *thumbQueue) add(key thumbKey, e core.Entry) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if r := q.running[key.path]; r != nil && r.gen == q.gen {
		return
	}
	for _, j := range q.pending {
		if j.key.path == key.path {
			return
		}
	}
	q.pending = append(q.pending, thumbJob{key: key, entry: e, gen: q.gen})
	if q.active < q.workers {
		q.active++
		go q.work()
	}
}

func (q *thumbQueue) work() {
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.active--
			q.mu.Unlock()
			return
		}
		job := q.pending[0]
		q.pending = q.pending[1:]
		ctx, cancel := context.WithCancel(context.Background())
		run := &thumbRun{cancel: cancel, gen: job.gen}
		q.running[job.key.path] = run
		q.mu.Unlock()

		q.load(ctx, job)
		cancel()

		q.mu.Lock()
		if q.running[job.key.path] == run {
			delete(q.running, job.key.path)
		}
		q.mu.Unlock()
	}
}

// drop forgets path's queued load and cancels a running one.
func (q *thumbQueue) drop(path string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, j := range q.pending {
		if j.key.path == path {
			q.pending = append(q.pending[:i], q.pending[i+1:]...)
			break
		}
	}
	if r := q.running[path]; r != nil {
		r.cancel()
	}
}

// cancelAll drops every queued load, cancels the running ones and starts a
// new generation, so results already on their way are recognized as stale.
func (q *thumbQueue) cancelAll() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.gen++
	q.pending = nil
	for _, r := range q.running {
		r.cancel()
	}
}

// current reports whether gen is the queue's generation.
func (q *thumbQueue) current(gen uint64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return gen == q.gen
}

// waiting is the number of queued loads, not counting running ones.
func (q *thumbQueue) waiting() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending)
}

// lru is a least-recently-used cache bounded by entry count and by the sum
// of the sizes given to put. It is not safe for concurrent use.
type lru[K comparable, V any] struct {
	maxEntries int
	maxBytes   int64
	bytes      int64
	order      *list.List // front is most recent
	items      map[K]*list.Element
}

type lruItem[K comparable, V any] struct {
	key  K
	val  V
	size int64
}

func newLRU[K comparable, V any](maxEntries int, maxBytes int64) *lru[K, V] {
	return &lru[K, V]{maxEntries: max(1, maxEntries), maxBytes: maxBytes, order: list.New(), items: map[K]*list.Element{}}
}

func (c *lru[K, V]) get(key K) (V, bool) {
	el, ok := c.items[key]
	if !ok {
		var zero V
		return zero, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*lruItem[K, V]).val, true
}

// put stores val, then evicts the least recently used items while either
// bound is exceeded. An item larger than maxBytes evicts everything,
// itself included.
func (c *lru[K, V]) put(key K, val V, size int64) {
	if el, ok := c.items[key]; ok {
		it := el.Value.(*lruItem[K, V])
		c.bytes += size - it.size
		it.val, it.size = val, size
		c.order.MoveToFront(el)
	} else {
		c.items[key] = c.order.PushFront(&lruItem[K, V]{key: key, val: val, size: size})
		c.bytes += size
	}
	for len(c.items) > c.maxEntries || (c.maxBytes > 0 && c.bytes > c.maxBytes) {
		el := c.order.Back()
		it := el.Value.(*lruItem[K, V])
		c.order.Remove(el)
		delete(c.items, it.key)
		c.bytes -= it.size
	}
}

func (c *lru[K, V]) clear() {
	c.order.Init()
	clear(c.items)
	c.bytes = 0
}

func (c *lru[K, V]) len() int { return len(c.items) }
