package core

import (
	"context"
	"sort"
	"strings"
	"sync"
)

// Explorer turns FileSystem results into the Entries shown by the UI. It is
// the primary test seam for browsing behaviour.
type Explorer struct {
	files FileSystem

	mu       sync.Mutex
	folder   string
	entries  []Entry
	back     []string
	forward  []string
	listStop context.CancelFunc
	listGen  uint64
}

// NewExplorer creates an Explorer backed by a FileSystem adapter.
func NewExplorer(files FileSystem) *Explorer {
	return &Explorer{files: files}
}

// ListFolder returns the Entries of a Folder in default order: Folders before
// Files, then Name ascending and case-insensitively.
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
		entries = append(entries, Entry{
			Name:     info.Name,
			Path:     info.Path,
			Kind:     kind,
			Type:     TypeName(info),
			Size:     info.Size,
			SizeText: FormatSize(info.Size),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Kind != entries[j].Kind {
			return entries[i].Kind == FolderKind
		}
		left, right := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if left != right {
			return left < right
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}
