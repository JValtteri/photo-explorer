package core

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
)

var (
	// ErrNoBack means there is no previous Folder in the navigation history.
	ErrNoBack = errors.New("no Folder to go back to")
	// ErrNoForward means there is no later Folder in the navigation history.
	ErrNoForward = errors.New("no Folder to go forward to")
	// ErrNoParent means the current Folder is the top of its path.
	ErrNoParent = errors.New("no parent Folder")
)

// Breadcrumb is one clickable segment of the current Folder's path.
type Breadcrumb struct {
	Name string
	Path string
}

// ChildFolder is one selectable Folder offered by the left folder tree.
type ChildFolder struct {
	Name string
	Path string
}

type listMode uint8

const (
	listOpen listMode = iota
	listNavigate
	listBack
	listForward
	listRefresh
)

// Open lists a Folder and makes it the current Folder without adding a history
// entry. It is used for the Folder shown when the shell starts.
func (e *Explorer) Open(ctx context.Context, folder string) ([]Entry, error) {
	return e.runList(ctx, path.Clean(folder), listOpen)
}

// Navigate lists a Folder, adds the current Folder to the back history and
// clears the forward history. It is used by breadcrumb clicks and tree
// selections.
func (e *Explorer) Navigate(ctx context.Context, folder string) ([]Entry, error) {
	return e.runList(ctx, path.Clean(folder), listNavigate)
}

// Back lists the previous Folder in the navigation history.
func (e *Explorer) Back(ctx context.Context) ([]Entry, error) {
	e.mu.Lock()
	if len(e.back) == 0 {
		e.mu.Unlock()
		return nil, ErrNoBack
	}
	folder := e.back[len(e.back)-1]
	e.mu.Unlock()
	return e.runList(ctx, folder, listBack)
}

// Forward lists the next Folder in the navigation history.
func (e *Explorer) Forward(ctx context.Context) ([]Entry, error) {
	e.mu.Lock()
	if len(e.forward) == 0 {
		e.mu.Unlock()
		return nil, ErrNoForward
	}
	folder := e.forward[0]
	e.mu.Unlock()
	return e.runList(ctx, folder, listForward)
}

// Up lists the parent of the current Folder.
func (e *Explorer) Up(ctx context.Context) ([]Entry, error) {
	e.mu.Lock()
	folder := e.folder
	e.mu.Unlock()
	if folder == "" || path.Dir(folder) == folder {
		return nil, ErrNoParent
	}
	return e.runList(ctx, path.Dir(folder), listNavigate)
}

// CurrentFolder is the Folder whose Entries are shown in the detail view.
func (e *Explorer) CurrentFolder() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.folder
}

// Entries returns the Entries currently shown in the detail view.
func (e *Explorer) Entries() []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Entry(nil), e.entries...)
}

// Breadcrumbs returns the clickable segments of the current Folder path.
func (e *Explorer) Breadcrumbs() []Breadcrumb {
	e.mu.Lock()
	folder := e.folder
	e.mu.Unlock()
	return breadcrumbs(folder)
}

// ChildFolders returns the direct child Folders of a Folder for the left
// folder tree, in case-insensitive Name order. Files are omitted. It lists
// through the FileSystem port only: it reads no Photo metadata and leaves the
// status and the current Folder's classification untouched.
func (e *Explorer) ChildFolders(ctx context.Context, folder string) ([]ChildFolder, error) {
	infos, err := e.files.List(ctx, folder)
	if err != nil {
		return nil, err
	}
	folders := make([]ChildFolder, 0, len(infos))
	for _, info := range infos {
		if info.IsFolder {
			folders = append(folders, ChildFolder{Name: info.Name, Path: info.Path})
		}
	}
	sort.Slice(folders, func(i, j int) bool {
		left, right := strings.ToLower(folders[i].Name), strings.ToLower(folders[j].Name)
		if left != right {
			return left < right
		}
		return folders[i].Name < folders[j].Name
	})
	return folders, nil
}

// CanBack reports whether Back has a Folder to return to.
func (e *Explorer) CanBack() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.back) > 0
}

// CanForward reports whether Forward has a Folder to go to.
func (e *Explorer) CanForward() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.forward) > 0
}

// CanUp reports whether the current Folder has a parent other than itself.
func (e *Explorer) CanUp() bool {
	e.mu.Lock()
	folder := e.folder
	e.mu.Unlock()
	if folder == "" {
		return false
	}
	return path.Dir(folder) != folder
}

func (e *Explorer) runList(ctx context.Context, folder string, mode listMode) ([]Entry, error) {
	e.publishMu.Lock()
	e.mu.Lock()
	oldFolder := e.folder
	if e.listStop != nil {
		e.listStop()
	}
	e.listGen++
	gen := e.listGen
	listCtx, cancel := context.WithCancel(ctx)
	e.listStop = cancel
	e.mu.Unlock()
	e.publishMu.Unlock()

	// The listing returns file fields at once, plus any cached Photo
	// metadata; the rest is read in the background by streamMetadata.
	infos, entries, err := e.listEntries(listCtx, folder)
	var pending []FileInfo
	if err == nil {
		pending = e.pendingMetadata(infos, entries)
		classifyEntries(entries)
		entries = SortEntries(entries, e.CurrentSort())
	}

	e.mu.Lock()
	if e.listGen != gen {
		e.mu.Unlock()
		cancel()
		return nil, context.Canceled
	}
	if err != nil {
		e.mu.Unlock()
		cancel()
		return nil, err
	}
	rejected := false
	switch mode {
	case listOpen:
		e.folder = folder
		e.back = nil
		e.forward = nil
	case listNavigate:
		if folder != e.folder {
			e.back = append(e.back, e.folder)
			e.forward = nil
			e.folder = folder
		}
	case listBack:
		if len(e.back) == 0 || e.back[len(e.back)-1] != folder {
			rejected = true
		} else {
			e.forward = append([]string{e.folder}, e.forward...)
			e.back = e.back[:len(e.back)-1]
			e.folder = folder
		}
	case listForward:
		if len(e.forward) == 0 || e.forward[0] != folder {
			rejected = true
		} else {
			e.back = append(e.back, e.folder)
			e.forward = e.forward[1:]
			e.folder = folder
		}
	case listRefresh:
		// The current Folder and its history are unchanged.
	}
	if rejected {
		e.mu.Unlock()
		cancel()
		return nil, context.Canceled
	}
	e.entries = append([]Entry(nil), entries...)
	e.folderIsPhoto = folderHasPhotoMetadata(entries)
	e.problems = nil
	e.selection = nil
	e.folderCounts[folder] = len(entries)
	e.applyChildSizesLocked(ctx, oldFolder, infos)
	newFolder := e.folder
	result := e.entriesCopyLocked()
	previous, done := e.metaDone, make(chan struct{})
	e.metaDone = done
	e.mu.Unlock()

	if len(pending) > 0 {
		go e.streamMetadata(listCtx, cancel, gen, pending, previous, done)
	} else {
		cancel()
		go func() {
			if previous != nil {
				<-previous
			}
			close(done)
		}()
	}

	e.applyFolderSizeNavigation(oldFolder, newFolder, ctx)
	return result, nil
}

func (e *Explorer) entriesCopyLocked() []Entry {
	return append([]Entry(nil), e.entries...)
}

func breadcrumbs(folder string) []Breadcrumb {
	if folder == "" {
		return nil
	}
	cleaned := path.Clean(folder)
	if !path.IsAbs(cleaned) {
		return []Breadcrumb{{Name: cleaned, Path: cleaned}}
	}
	crumbs := []Breadcrumb{{Name: "/", Path: "/"}}
	current := "/"
	for _, part := range strings.Split(strings.Trim(cleaned, "/"), "/") {
		if part == "" {
			continue
		}
		current = path.Join(current, part)
		crumbs = append(crumbs, Breadcrumb{Name: part, Path: current})
	}
	return crumbs
}
