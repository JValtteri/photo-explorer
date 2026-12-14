package gtkui

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestLRUBoundsEntriesAndBytes(t *testing.T) {
	c := newLRU[string, int](3, 100)
	c.put("a", 1, 10)
	c.put("b", 2, 10)
	c.put("c", 3, 10)
	c.get("a") // a is now the most recent
	c.put("d", 4, 10)
	if _, ok := c.get("b"); ok || c.len() != 3 {
		t.Fatalf("count bound: b kept or len %d", c.len())
	}
	c.put("e", 5, 85) // 30+85 > 100: evicts c then a, the least recent
	if _, ok := c.get("d"); !ok || c.len() != 2 || c.bytes != 95 {
		t.Fatalf("byte bound: d kept %v, len %d bytes %d", ok, c.len(), c.bytes)
	}
	c.put("e", 6, 20)
	if v, ok := c.get("e"); !ok || v != 6 || c.bytes != 30 {
		t.Fatalf("replace: %v %v bytes %d", v, ok, c.bytes)
	}
	c.put("huge", 7, 200)
	if c.len() != 0 || c.bytes != 0 {
		t.Fatalf("oversized item: len %d bytes %d", c.len(), c.bytes)
	}
	c.put("x", 1, 1)
	c.clear()
	if c.len() != 0 || c.bytes != 0 {
		t.Fatal("clear left items")
	}
}

func key(p string) thumbKey { return thumbKey{path: p} }

func TestThumbQueueBoundsWorkersAndDedupes(t *testing.T) {
	var running, peak atomic.Int32
	var mu sync.Mutex
	seen := map[string]int{}
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(10)
	q := newThumbQueue(3, func(ctx context.Context, j thumbJob) {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-release
		running.Add(-1)
		mu.Lock()
		seen[j.key.path]++
		mu.Unlock()
		wg.Done()
	})
	for i := range 10 {
		p := fmt.Sprint(i)
		q.add(key(p), core.Entry{Path: p})
		q.add(key(p), core.Entry{Path: p}) // duplicate while queued
	}
	close(release)
	wg.Wait()
	if peak.Load() > 3 {
		t.Fatalf("%d loads ran at once, want at most 3", peak.Load())
	}
	for i := range 10 {
		if n := seen[fmt.Sprint(i)]; n != 1 {
			t.Fatalf("path %d loaded %d times", i, n)
		}
	}
}

func TestThumbQueueDropAndCancelAll(t *testing.T) {
	started := make(chan string, 10)
	cancelled := make(chan string, 10)
	q := newThumbQueue(1, func(ctx context.Context, j thumbJob) {
		started <- j.key.path
		select {
		case <-ctx.Done():
			cancelled <- j.key.path
		case <-time.After(5 * time.Second):
		}
	})
	q.add(key("a"), core.Entry{})
	if p := <-started; p != "a" {
		t.Fatalf("started %q", p)
	}
	q.add(key("b"), core.Entry{})
	q.add(key("c"), core.Entry{})
	q.drop("b") // queued: never starts
	q.drop("a") // running: cancelled
	if p := <-cancelled; p != "a" {
		t.Fatalf("cancelled %q", p)
	}
	if p := <-started; p != "c" {
		t.Fatalf("after drop started %q, want c", p)
	}
	gen := q.gen
	q.add(key("d"), core.Entry{})
	q.cancelAll()
	if p := <-cancelled; p != "c" {
		t.Fatalf("cancelAll cancelled %q", p)
	}
	if q.waiting() != 0 || q.current(gen) {
		t.Fatal("cancelAll left queued loads or the old generation")
	}
	// The same path loads again in the new generation even before the
	// cancelled load has finished.
	q.add(key("c"), core.Entry{})
	select {
	case p := <-started:
		if p != "c" {
			t.Fatalf("started %q, want c", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("re-added path never loaded")
	}
	q.cancelAll()
	<-cancelled
}
