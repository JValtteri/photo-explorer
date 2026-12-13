package preview

import (
	"container/list"
	"sync"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// DefaultCacheEntries and DefaultCacheBytes bound the in-memory thumbnail
// cache; whichever limit is reached first evicts the least recently used
// preview. Previews are downscaled to DefaultMaxEdge before caching, so an
// entry is typically well under 1 MiB; the byte bound still caps memory if
// some Photos encode unusually large. There is no persistent thumbnail
// database: evicted previews are simply rendered again.
const (
	DefaultCacheEntries       = 64
	DefaultCacheBytes   int64 = 64 << 20
)

type cacheKey struct {
	Path     string
	Size     int64
	Modified int64
	Mode     core.PreviewMode
}

type cacheRecord struct {
	key   cacheKey
	image core.PreviewImage
}

// thumbnailCache is a bounded LRU cache. The key includes the path, byte size
// and modification time so a changed Photo can never reuse a stale preview.
type thumbnailCache struct {
	mu       sync.Mutex
	capacity int
	maxBytes int64
	bytes    int64
	entries  map[cacheKey]*list.Element
	order    *list.List
}

func newThumbnailCache(capacity int, maxBytes int64) *thumbnailCache {
	if capacity < 1 {
		capacity = 1
	}
	return &thumbnailCache{
		capacity: capacity,
		maxBytes: maxBytes,
		entries:  make(map[cacheKey]*list.Element),
		order:    list.New(),
	}
}

func (c *thumbnailCache) get(key cacheKey) (core.PreviewImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return core.PreviewImage{}, false
	}
	c.order.MoveToFront(element)
	return cloneImage(element.Value.(*cacheRecord).image), true
}

func (c *thumbnailCache) put(key cacheKey, image core.PreviewImage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.entries[key]; ok {
		record := element.Value.(*cacheRecord)
		c.bytes -= int64(len(record.image.Data))
		record.image = cloneImage(image)
		c.bytes += int64(len(record.image.Data))
		c.order.MoveToFront(element)
	} else {
		record := &cacheRecord{key: key, image: cloneImage(image)}
		c.entries[key] = c.order.PushFront(record)
		c.bytes += int64(len(record.image.Data))
	}
	// A preview larger than the whole byte budget evicts everything,
	// itself included.
	for len(c.entries) > c.capacity || (c.maxBytes > 0 && c.bytes > c.maxBytes) {
		oldest := c.order.Back()
		if oldest == nil {
			return
		}
		record := oldest.Value.(*cacheRecord)
		delete(c.entries, record.key)
		c.bytes -= int64(len(record.image.Data))
		c.order.Remove(oldest)
	}
}

func cloneImage(image core.PreviewImage) core.PreviewImage {
	image.Data = append([]byte(nil), image.Data...)
	return image
}
