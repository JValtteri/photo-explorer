package core

import (
	"context"
	"path"
	"strings"
	"sync"
)

// MetadataRead is the outcome of reading one Photo's Metadata Fields. Results
// are returned in the same order as the Files passed to MetadataLoader.Load.
type MetadataRead struct {
	File     FileInfo
	Metadata Metadata
	Err      error
}

type metadataCacheKey struct {
	Path     string
	Size     int64
	Modified int64
}

func cacheKey(file FileInfo) metadataCacheKey {
	return metadataCacheKey{Path: file.Path, Size: file.Size, Modified: file.Modified.UnixNano()}
}

// MetadataLoader reads Photo metadata through a bounded pool of background
// workers. The bound holds across concurrent loads, so a listing that is
// being cancelled and its replacement never read more Files at once than the
// configured number of workers. Results are cached in memory by path, size and
// modification time; failures are not cached so a later visit can retry. It
// holds no decoders and performs no filesystem calls of its own.
type MetadataLoader struct {
	reader  MetadataReader
	workers int
	slots   chan struct{}

	mu    sync.Mutex
	cache map[metadataCacheKey]Metadata
}

// NewMetadataLoader creates a loader with at most workers concurrent reads.
func NewMetadataLoader(reader MetadataReader, workers int) *MetadataLoader {
	if workers < 1 {
		workers = 1
	}
	return &MetadataLoader{
		reader:  reader,
		workers: workers,
		slots:   make(chan struct{}, workers),
		cache:   make(map[metadataCacheKey]Metadata),
	}
}

// Load reads metadata for the Photo Files in files. Cancelled or unprocessed
// Files get a result carrying ctx's error and blank Metadata Fields.
func (l *MetadataLoader) Load(ctx context.Context, files []FileInfo) []MetadataRead {
	photos := photoInfos(files)
	results := make([]MetadataRead, len(photos))
	processed := make([]bool, len(photos))
	for i, file := range photos {
		results[i] = MetadataRead{File: file, Err: ctx.Err()}
	}
	if len(photos) == 0 || l.reader == nil {
		return results
	}
	for read := range l.stream(ctx, photos) {
		results[read.index] = read.MetadataRead
		processed[read.index] = true
	}
	if err := ctx.Err(); err != nil {
		for i := range results {
			if !processed[i] {
				results[i].Err = err
			}
		}
	}
	return results
}

// Stream reads metadata for the Photo Files in files and delivers each result
// as soon as it is read, in completion order. The channel is closed when every
// File has been read or ctx is cancelled; Files not read before cancellation
// produce no result. The channel is buffered for every result, so workers
// never block on a consumer that stops reading and no goroutine outlives the
// work.
func (l *MetadataLoader) Stream(ctx context.Context, files []FileInfo) <-chan MetadataRead {
	photos := photoInfos(files)
	out := make(chan MetadataRead, len(photos))
	if len(photos) == 0 || l.reader == nil {
		close(out)
		return out
	}
	go func() {
		defer close(out)
		for read := range l.stream(ctx, photos) {
			out <- read.MetadataRead
		}
	}()
	return out
}

// Cached returns the cached metadata for an unchanged Photo without reading it.
func (l *MetadataLoader) Cached(file FileInfo) (Metadata, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	metadata, ok := l.cache[cacheKey(file)]
	return metadata, ok
}

type indexedRead struct {
	MetadataRead
	index int
}

// stream runs the worker pool over photos. Each worker takes a loader-wide
// slot per read, so the bound also covers loads running at the same time.
func (l *MetadataLoader) stream(ctx context.Context, photos []FileInfo) <-chan indexedRead {
	out := make(chan indexedRead, len(photos))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(l.workers, len(photos)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				select {
				case <-ctx.Done():
					continue
				case l.slots <- struct{}{}:
				}
				if ctx.Err() == nil {
					out <- indexedRead{MetadataRead: l.readOne(ctx, photos[index]), index: index}
				}
				<-l.slots
			}
		}()
	}
	go func() {
	enqueue:
		for i := range photos {
			select {
			case <-ctx.Done():
				break enqueue
			case jobs <- i:
			}
		}
		close(jobs)
		wg.Wait()
		close(out)
	}()
	return out
}

func photoInfos(files []FileInfo) []FileInfo {
	photos := make([]FileInfo, 0, len(files))
	for _, file := range files {
		if !file.IsFolder && IsPhotoName(file.Name) {
			photos = append(photos, file)
		}
	}
	return photos
}

func (l *MetadataLoader) readOne(ctx context.Context, file FileInfo) MetadataRead {
	key := cacheKey(file)
	l.mu.Lock()
	cached, ok := l.cache[key]
	l.mu.Unlock()
	if ok {
		return MetadataRead{File: file, Metadata: cached}
	}
	metadata, err := l.reader.Read(ctx, file)
	if err != nil {
		return MetadataRead{File: file, Err: err}
	}
	l.mu.Lock()
	l.cache[key] = metadata
	l.mu.Unlock()
	return MetadataRead{File: file, Metadata: metadata}
}

// IsPhotoName classifies a File by extension only, as specified for v1. Magic
// bytes are deliberately not inspected; a mislabelled File may end up with
// blank Metadata Fields.
func IsPhotoName(name string) bool {
	if name == "" {
		return false
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if _, ok := photoTypes[ext]; ok {
		return true
	}
	return rawExtensions[ext]
}

// IsRawName reports whether a File's extension names a camera RAW Photo.
func IsRawName(name string) bool {
	if name == "" {
		return false
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	return rawExtensions[ext]
}
