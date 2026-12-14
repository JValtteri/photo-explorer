package core

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Explorer turns FileSystem results into the Entries shown by the UI. It is
// the primary test seam for browsing behaviour.
type Explorer struct {
	files    FileSystem
	metadata *MetadataLoader
	config   Configuration
	prefs    Preferences

	mu            sync.RWMutex
	problems      []string
	folder        string
	folderIsPhoto bool
	entries       []Entry
	selection     []Entry
	back          []string
	forward       []string
	listStop      context.CancelFunc
	listGen       uint64
	metaDone      chan struct{}
	metaListeners map[uint64]func(MetadataUpdate)
	// publishMu orders metadata publication against the start of a new
	// listing, so no update of a superseded listing is delivered after it.
	publishMu sync.Mutex

	grace        time.Duration
	clock        Clock
	folderCounts map[string]int
	listeners    map[uint64]func(StatusBar)
	listenerGen  uint64

	// childSizes measures the child Folders of the shown Folder, and of
	// Folders left within the grace period, by Folder.
	childSizes map[string]*childSizeGroup
	// folderSizes caches finished child Folder sizes by Path for the
	// session; sizeToken numbers their measurements.
	folderSizes   map[string]childSize
	sizeToken     uint64
	sizeListeners map[uint64]func(FolderSizesUpdate)
}

func newExplorer(files FileSystem) *Explorer {
	return &Explorer{
		files:        files,
		prefs:        DefaultPreferences(""),
		grace:        5 * time.Second,
		clock:        systemClock{},
		folderCounts: make(map[string]int),
		listeners:    make(map[uint64]func(StatusBar)),

		metaListeners: make(map[uint64]func(MetadataUpdate)),
		childSizes:    make(map[string]*childSizeGroup),
		folderSizes:   make(map[string]childSize),
		sizeListeners: make(map[uint64]func(FolderSizesUpdate)),
	}
}

// ListFolder returns the Entries of a Folder in default order: Folders before
// Files, then Name ascending and case-insensitively. Unlike the navigation
// commands it waits for every Photo's metadata, so it suits one-shot callers
// and tests. Photo Metadata Fields are blank for Folders, Non-photo files and
// unreadable Photos.
func (e *Explorer) ListFolder(ctx context.Context, folder string) ([]Entry, error) {
	infos, entries, err := e.listEntries(ctx, folder)
	if err != nil {
		return nil, err
	}
	if e.metadata != nil {
		problems := applyReads(entries, e.metadata.Load(ctx, infos), nil)
		e.mu.Lock()
		e.problems = problems
		e.mu.Unlock()
	}
	photoFolder := classifyEntries(entries)
	e.mu.Lock()
	e.folderIsPhoto = photoFolder
	e.mu.Unlock()
	return SortEntries(entries, e.CurrentSort()), nil
}

// listEntries turns a FileSystem listing into Entries carrying file fields
// only, in listing order.
func (e *Explorer) listEntries(ctx context.Context, folder string) ([]FileInfo, []Entry, error) {
	infos, err := e.files.List(ctx, folder)
	if err != nil {
		return nil, nil, err
	}
	entries := make([]Entry, 0, len(infos))
	for _, info := range infos {
		kind := FileKind
		if info.IsFolder {
			kind = FolderKind
		}
		typeName := TypeName(info)
		entries = append(entries, Entry{
			Name:     info.Name,
			Path:     info.Path,
			Kind:     kind,
			Type:     typeName,
			Size:     info.Size,
			SizeText: FormatSize(info.Size),
			Metadata: Metadata{
				Name:        info.Name,
				Type:        typeName,
				Size:        info.Size,
				Created:     info.Created,
				Modified:    info.Modified,
				Owner:       info.Owner,
				Permissions: info.Permissions,
			},
		})
	}
	return infos, entries, nil
}

// applyReads merges metadata results into the matching Entries and returns
// one message per failed read. A Photo without Photo metadata is not a
// failure: its blank Fields already say so. When changed is not nil, the
// Paths of Entries that gained values are added to it.
func applyReads(entries []Entry, reads []MetadataRead, changed map[string]bool) []string {
	byPath := make(map[string]int, len(entries))
	for i, entry := range entries {
		byPath[entry.Path] = i
	}
	var problems []string
	for _, read := range reads {
		index, ok := byPath[read.File.Path]
		if !ok {
			continue
		}
		if errors.Is(read.Err, ErrNoPhotoMetadata) {
			continue
		}
		if read.Err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", read.File.Name, read.Err))
			continue
		}
		merged := mergePhotoMetadata(entries[index].Metadata, read.Metadata)
		if changed != nil && merged != entries[index].Metadata {
			changed[read.File.Path] = true
		}
		entries[index].Metadata = merged
	}
	return problems
}

// classifyEntries marks the Folder Entries of a Photo Folder listing and
// reports whether the listing is a Photo Folder.
func classifyEntries(entries []Entry) bool {
	photoFolder := folderHasPhotoMetadata(entries)
	for i := range entries {
		if entries[i].Kind == FolderKind {
			entries[i].IsPhotoFolder = photoFolder
		}
	}
	return photoFolder
}

// folderHasPhotoMetadata reports whether a listing contains a Photo whose
// metadata was read successfully. It drives both Folder classification and
// detail profile selection.
func folderHasPhotoMetadata(entries []Entry) bool {
	for _, entry := range entries {
		if entry.Kind == FileKind && entry.Metadata.HasPhotoValues() {
			return true
		}
	}
	return false
}

// mergePhotoMetadata copies only Photo Metadata Fields, keeping core's
// filesystem-derived common fields authoritative.
func mergePhotoMetadata(base, photo Metadata) Metadata {
	base.DateTaken = photo.DateTaken
	base.Camera = photo.Camera
	base.Lens = photo.Lens
	base.FocalLength = photo.FocalLength
	base.ExposureTime = photo.ExposureTime
	base.ISO = photo.ISO
	base.Aperture = photo.Aperture
	base.Resolution = photo.Resolution
	return base
}

// Status returns a one-line, non-modal status message for the last Folder
// listing, such as "Couldn't read photo details for 2 files". It is empty
// when every Photo was read; Photos without Photo metadata do not count.
// MetadataProblems has the full text.
func (e *Explorer) Status() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return metadataStatus(len(e.problems))
}

// MetadataProblems returns one message per Photo of the last Folder listing
// whose metadata could not be read, in the order they were read.
func (e *Explorer) MetadataProblems() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]string(nil), e.problems...)
}

func metadataStatus(failed int) string {
	switch failed {
	case 0:
		return ""
	case 1:
		return "Couldn't read photo details for 1 file"
	}
	return fmt.Sprintf("Couldn't read photo details for %d files", failed)
}
