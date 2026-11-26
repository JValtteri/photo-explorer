package core

import (
	"context"
	"fmt"
	"strings"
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
	status        string
	folder        string
	folderIsPhoto bool
	entries       []Entry
	selection     []Entry
	back          []string
	forward       []string
	listStop      context.CancelFunc
	listGen       uint64

	grace        time.Duration
	clock        Clock
	scans        map[string]*folderScan
	folderCounts map[string]int
	scanGen      uint64
	listeners    map[uint64]func(StatusBar)
	listenerGen  uint64
}

// NewExplorer creates an Explorer backed by a FileSystem adapter. Common
// Metadata Fields are filled from FileInfo; Photo metadata is left blank.
func NewExplorer(files FileSystem, options ...ExplorerOption) *Explorer {
	e := newExplorer(files, nil)
	for _, option := range options {
		option(e)
	}
	if e.clock == nil {
		e.clock = systemClock{}
	}
	return e
}

func newExplorer(files FileSystem, metadata *MetadataLoader) *Explorer {
	return &Explorer{
		files:        files,
		metadata:     metadata,
		prefs:        DefaultPreferences(""),
		grace:        5 * time.Second,
		clock:        systemClock{},
		scans:        make(map[string]*folderScan),
		folderCounts: make(map[string]int),
		listeners:    make(map[uint64]func(StatusBar)),
	}
}

// NewExplorerWithMetadata creates an Explorer that also reads Photo Metadata
// Fields through a bounded, cancellable MetadataLoader.
func NewExplorerWithMetadata(files FileSystem, reader MetadataReader, workers int) *Explorer {
	return newExplorer(files, NewMetadataLoader(reader, workers))
}

// ListFolder returns the Entries of a Folder in default order: Folders before
// Files, then Name ascending and case-insensitively. Photo Metadata Fields
// are blank for Folders, Non-photo files and unreadable Photos.
func (e *Explorer) ListFolder(ctx context.Context, folder string) ([]Entry, error) {
	infos, err := e.files.List(ctx, folder)
	if err != nil {
		return nil, err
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
	e.applyMetadata(ctx, infos, entries)
	return SortEntries(entries, e.CurrentSort()), nil
}

// applyMetadata attaches Photo metadata to the matching Entries, records
// failures as a status message and classifies the Folder.
func (e *Explorer) applyMetadata(ctx context.Context, infos []FileInfo, entries []Entry) {
	byPath := make(map[string]int, len(entries))
	for i, entry := range entries {
		byPath[entry.Path] = i
	}
	if e.metadata != nil {
		reads := e.metadata.Load(ctx, infos)
		problems := make([]string, 0, len(reads))
		for _, read := range reads {
			index, ok := byPath[read.File.Path]
			if !ok {
				continue
			}
			if read.Err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", read.File.Name, read.Err))
				continue
			}
			entries[index].Metadata = mergePhotoMetadata(entries[index].Metadata, read.Metadata)
		}
		e.setStatus(strings.Join(problems, "; "))
	}
	if folderHasPhotoMetadata(entries) {
		for i := range entries {
			if entries[i].Kind == FolderKind {
				entries[i].IsPhotoFolder = true
			}
		}
	}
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

func (e *Explorer) setStatus(status string) {
	e.mu.Lock()
	e.status = status
	e.mu.Unlock()
}

// Status returns a non-modal status message for the last Folder listing, such
// as an unreadable Photo. It is empty when nothing went wrong.
func (e *Explorer) Status() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.status
}
