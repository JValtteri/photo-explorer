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

// MetadataLoader reads Photo metadata through a bounded pool of background
// workers. Results are cached in memory by path, size and modification time;
// failures are not cached so a later visit can retry. It holds no decoders
// and performs no filesystem calls of its own.
type MetadataLoader struct {
	reader  MetadataReader
	workers int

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
		cache:   make(map[metadataCacheKey]Metadata),
	}
}

// Load reads metadata for the Photo Files in files. Cancelled or unprocessed
// Files get a result carrying ctx's error and blank Metadata Fields.
func (l *MetadataLoader) Load(ctx context.Context, files []FileInfo) []MetadataRead {
	photos := make([]FileInfo, 0, len(files))
	for _, file := range files {
		if !file.IsFolder && IsPhotoName(file.Name) {
			photos = append(photos, file)
		}
	}
	results := make([]MetadataRead, len(photos))
	processed := make([]bool, len(photos))
	for i, file := range photos {
		results[i] = MetadataRead{File: file, Err: ctx.Err()}
	}
	if len(photos) == 0 || l.reader == nil {
		return results
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := l.workers
	if workers > len(photos) {
		workers = len(photos)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case index, ok := <-jobs:
					if !ok {
						return
					}
					if err := ctx.Err(); err != nil {
						results[index].Err = err
						processed[index] = true
						continue
					}
					results[index] = l.readOne(ctx, photos[index])
					processed[index] = true
				}
			}
		}()
	}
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
	if err := ctx.Err(); err != nil {
		for i := range results {
			if !processed[i] {
				results[i].Err = err
			}
		}
	}
	return results
}

func (l *MetadataLoader) readOne(ctx context.Context, file FileInfo) MetadataRead {
	key := metadataCacheKey{
		Path:     file.Path,
		Size:     file.Size,
		Modified: file.Modified.UnixNano(),
	}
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
