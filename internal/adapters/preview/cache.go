package preview

import (
	"container/list"
	"sync"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// DefaultCacheEntries bounds the in-memory thumbnail cache. There is no
// persistent thumbnail database: evicted previews are simply rendered again.
const DefaultCacheEntries = 64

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
	entries  map[cacheKey]*list.Element
	order    *list.List
}

func newThumbnailCache(capacity int) *thumbnailCache {
	if capacity < 1 {
		capacity = 1
	}
	return &thumbnailCache{
		capacity: capacity,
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
		element.Value.(*cacheRecord).image = cloneImage(image)
		c.order.MoveToFront(element)
		return
	}
	record := &cacheRecord{key: key, image: cloneImage(image)}
	c.entries[key] = c.order.PushFront(record)
	for len(c.entries) > c.capacity {
		oldest := c.order.Back()
		if oldest == nil {
			return
		}
		delete(c.entries, oldest.Value.(*cacheRecord).key)
		c.order.Remove(oldest)
	}
}

func cloneImage(image core.PreviewImage) core.PreviewImage {
	image.Data = append([]byte(nil), image.Data...)
	return image
}
