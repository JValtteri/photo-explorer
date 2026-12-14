package core

import (
	"context"
	"path"
	"sync"
)

// childSizeWorkers bounds how many child Folders of one shown Folder are
// measured at once. A Folder left behind keeps its workers only for the
// grace period, so a few Folders at most are measured at a time.
const childSizeWorkers = 2

// FolderSizesUpdate reports child Folder sizes measured after a navigation
// command returned its Entries. It is only published while Folder is the
// current Folder.
type FolderSizesUpdate struct {
	// Folder is the shown Folder whose child Folders were measured.
	Folder string
	// Entries is the whole listing in the current sort order, as
	// Explorer.Entries returns it.
	Entries []Entry
	// Changed holds the Paths of the child Folders measured in this batch.
	Changed []string
}

type childSize struct {
	state FolderSizeState
	size  int64
}

// childSizeGroup measures the child Folders of one Folder. It outlives the
// listing: it stays while the Folder is shown and for the grace period
// after the user leaves it, so returning in time keeps finished sizes and
// continues the rest.
type childSizeGroup struct {
	ctx     context.Context
	cancel  context.CancelFunc
	away    Timer
	awayGen uint64
	sizes   map[string]childSize
	queue   []FileInfo
	running int
	// filesystem is the measured Folder's own filesystem, read once by
	// the first worker, so child Folders mounted from elsewhere are skipped.
	statOnce   sync.Once
	filesystem string
	// pending holds measured Paths not yet published; publishing marks the
	// one worker that is publishing them, so results batch up meanwhile.
	pending    []string
	publishing bool
}

// OnFolderSizesChanged registers a listener for child Folder sizes measured
// in the background. It returns an unsubscribe function. Like metadata
// listeners, it runs on a core goroutine outside the Explorer lock.
func (e *Explorer) OnFolderSizesChanged(listener func(FolderSizesUpdate)) func() {
	e.mu.Lock()
	e.listenerGen++
	id := e.listenerGen
	e.sizeListeners[id] = listener
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.sizeListeners, id)
		e.mu.Unlock()
	}
}

// applyChildSizesLocked runs inside a successful listing, before its Entries
// are returned. It gives the Folder left behind its grace period, marks the
// shown Folder's child Folders with their known size or as calculating, and
// queues the unknown ones. Like the Folder Size scan, it does not measure
// symbolic links: they keep their listed size.
func (e *Explorer) applyChildSizesLocked(ctx context.Context, oldFolder string, infos []FileInfo) {
	folder := e.folder
	if oldFolder != "" && oldFolder != folder {
		e.scheduleChildSizesAwayLocked(oldFolder)
	}
	group, ok := e.childSizes[folder]
	if !ok {
		groupCtx, cancel := context.WithCancel(ctx)
		group = &childSizeGroup{ctx: groupCtx, cancel: cancel, sizes: make(map[string]childSize)}
		e.childSizes[folder] = group
	}
	if group.away != nil {
		group.away.Stop()
		group.away = nil
	}
	group.awayGen++
	byPath := make(map[string]FileInfo, len(infos))
	for _, info := range infos {
		byPath[info.Path] = info
	}
	for i := range e.entries {
		entry := &e.entries[i]
		info := byPath[entry.Path]
		if entry.Kind != FolderKind || info.IsSymlink {
			continue
		}
		known, ok := group.sizes[entry.Path]
		if !ok {
			known = childSize{state: FolderSizeCalculating}
			group.sizes[entry.Path] = known
			group.queue = append(group.queue, info)
		}
		setFolderSize(entry, known)
	}
	e.entries = SortEntries(e.entries, e.prefs.Sort)
	for group.running < childSizeWorkers && len(group.queue) > 0 {
		group.running++
		go e.measureChildren(folder, group)
	}
}

// setFolderSize shows a child Folder's measured size on its Entry. The
// Entry's own Size stays the listed size, so selection totals are unchanged.
func setFolderSize(entry *Entry, known childSize) {
	entry.Metadata.FolderSize = known.state
	entry.Metadata.Size = known.size
	entry.SizeText = entry.Metadata.FieldText(SizeField)
}

func (e *Explorer) scheduleChildSizesAwayLocked(folder string) {
	group, ok := e.childSizes[folder]
	if !ok || group.away != nil {
		return
	}
	group.awayGen++
	generation := group.awayGen
	group.away = e.clock.AfterFunc(e.grace, func() { e.dropChildSizes(folder, group, generation) })
}

// dropChildSizes ends a left Folder's child scans once its grace period has
// passed. Its sizes are forgotten, so showing it again measures them anew.
func (e *Explorer) dropChildSizes(folder string, group *childSizeGroup, generation uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.childSizes[folder] != group || group.awayGen != generation || e.folder == folder {
		return
	}
	delete(e.childSizes, folder)
	group.cancel()
}

// measureChildren is one worker of a group: it measures queued child
// Folders until the queue is empty or the group is dropped.
func (e *Explorer) measureChildren(folder string, group *childSizeGroup) {
	for {
		e.mu.Lock()
		if e.childSizes[folder] != group || len(group.queue) == 0 {
			group.running--
			e.mu.Unlock()
			return
		}
		info := group.queue[0]
		group.queue = group.queue[1:]
		e.mu.Unlock()

		group.statOnce.Do(func() {
			if stat, err := e.files.Stat(group.ctx, folder); err == nil {
				group.filesystem = stat.Filesystem
			}
		})
		child := info.Path
		var known childSize
		if group.filesystem != "" && info.Filesystem != "" && info.Filesystem != group.filesystem {
			// A mount point: measuring it would walk another filesystem,
			// which the Folder Size scan also skips.
			known = childSize{state: FolderSizeCancelled}
		} else if size, err := folderSize(group.ctx, e.files, path.Clean(child)); err != nil {
			known = childSize{state: FolderSizeCancelled}
		} else {
			known = childSize{state: FolderSizeReady, size: size}
		}

		e.mu.Lock()
		if e.childSizes[folder] != group {
			group.running--
			e.mu.Unlock()
			return
		}
		group.sizes[child] = known
		group.pending = append(group.pending, child)
		publish := !group.publishing
		group.publishing = true
		e.mu.Unlock()
		if publish {
			e.publishChildSizes(folder, group)
		}
	}
}

// publishChildSizes merges the group's measured sizes into the current
// Entries and notifies listeners, in batches, until nothing is pending.
// Sizes measured while the Folder is not shown are kept in the group and
// applied when it is shown again.
func (e *Explorer) publishChildSizes(folder string, group *childSizeGroup) {
	for {
		e.publishMu.Lock()
		e.mu.Lock()
		batch := group.pending
		group.pending = nil
		if len(batch) == 0 {
			group.publishing = false
			e.mu.Unlock()
			e.publishMu.Unlock()
			return
		}
		if e.childSizes[folder] != group || e.folder != folder {
			e.mu.Unlock()
			e.publishMu.Unlock()
			continue
		}
		changed := make(map[string]bool, len(batch))
		for _, child := range batch {
			changed[child] = true
		}
		entries := append([]Entry(nil), e.entries...)
		for i := range entries {
			if entries[i].Kind == FolderKind && changed[entries[i].Path] {
				setFolderSize(&entries[i], group.sizes[entries[i].Path])
			}
		}
		e.entries = SortEntries(entries, e.prefs.Sort)
		e.refreshSelectionLocked()
		update := FolderSizesUpdate{Folder: folder, Entries: e.entriesCopyLocked()}
		for _, entry := range update.Entries {
			if changed[entry.Path] {
				update.Changed = append(update.Changed, entry.Path)
			}
		}
		listeners := make([]func(FolderSizesUpdate), 0, len(e.sizeListeners))
		for _, listener := range e.sizeListeners {
			listeners = append(listeners, listener)
		}
		e.mu.Unlock()
		for _, listener := range listeners {
			listener(update)
		}
		e.publishMu.Unlock()
	}
}
