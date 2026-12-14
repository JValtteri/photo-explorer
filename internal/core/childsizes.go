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

// childSize is one child Folder's size. A child Folder that cannot be
// listed or is on another filesystem is FolderSizeCancelled ("—") and, like
// du -sx, left out of the Folder's total.
type childSize struct {
	state FolderSizeState
	size  int64
}

// childSizeGroup measures the child Folders of one Folder, and so its
// Folder Size: the Files listed in it plus its child Folders' sizes, each
// subtree walked once. Finished child sizes go to the Explorer's session
// cache (folderSizes), so they outlive the group. The group stays while the
// Folder is shown and for the grace period after the user leaves it, so
// returning in time continues the unfinished child Folders. A group whose
// grace period ran out while still measuring is cancelled but kept, so the
// Folder's total reads "—" until it is shown again; then only the child
// Folders missing from the cache are measured. A finished group is kept, as
// is its total.
type childSizeGroup struct {
	ctx       context.Context
	cancel    context.CancelFunc
	cancelled bool
	away      Timer
	awayGen   uint64
	// measuring maps each queued or running child Folder to the token of
	// its measurement. Invalidating the child drops its token, so a walk
	// that started before the change is not cached.
	measuring map[string]uint64
	// children are the Paths of the measured child Folders in the latest
	// listing, and files the sum of its File sizes, symbolic links left out.
	children []string
	files    int64
	// listed is the latest listing of the Folder by Path, so the child
	// Folders can be queued again when the preference is turned on.
	listed  map[string]FileInfo
	queue   []queuedChild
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

// queuedChild is a child Folder waiting for a worker, with the token of its
// measurement.
type queuedChild struct {
	info  FileInfo
	token uint64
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
// queues the unknown ones. Symbolic links are not followed: a linked child
// Folder has no size, and a linked File is not counted in the total. While
// the preference is off, nothing is queued and child Folders have no size.
func (e *Explorer) applyChildSizesLocked(ctx context.Context, oldFolder string, infos []FileInfo) {
	folder := e.folder
	if oldFolder != "" && oldFolder != folder {
		e.scheduleChildSizesAwayLocked(oldFolder)
	}
	group := e.shownGroupLocked(ctx, folder)
	group.listed = make(map[string]FileInfo, len(infos))
	group.files = 0
	for _, info := range infos {
		group.listed[info.Path] = info
		if !info.IsFolder && !info.IsSymlink {
			group.files += info.Size
		}
	}
	e.markChildSizesLocked(folder, group)
}

// shownGroupLocked returns the shown Folder's group, starting a new one when
// there is none or its measurement was cancelled. A new group keeps the
// listing of the one it replaces until the next listing.
func (e *Explorer) shownGroupLocked(ctx context.Context, folder string) *childSizeGroup {
	group, ok := e.childSizes[folder]
	if !ok || group.cancelled {
		groupCtx, cancel := context.WithCancel(ctx)
		next := &childSizeGroup{ctx: groupCtx, cancel: cancel, measuring: make(map[string]uint64)}
		if ok {
			next.listed, next.files = group.listed, group.files
		}
		group = next
		e.childSizes[folder] = group
	}
	if group.away != nil {
		group.away.Stop()
		group.away = nil
	}
	group.awayGen++
	return group
}

// markChildSizesLocked sets each child Folder Entry of the shown Folder to
// its known size, calculating, a link or off, queues the unknown ones when
// the preference is on, and starts the workers.
func (e *Explorer) markChildSizesLocked(folder string, group *childSizeGroup) {
	off := e.prefs.SkipChildFolderSizes
	group.children = group.children[:0]
	for i := range e.entries {
		entry := &e.entries[i]
		if entry.Kind != FolderKind {
			continue
		}
		info := group.listed[entry.Path]
		if info.IsSymlink {
			setFolderSize(entry, childSize{state: FolderSizeLink})
			continue
		}
		group.children = append(group.children, entry.Path)
		if off {
			setFolderSize(entry, childSize{state: FolderSizeOff})
			continue
		}
		known, ok := e.folderSizes[entry.Path]
		if !ok {
			known = childSize{state: FolderSizeCalculating}
			if _, queued := group.measuring[entry.Path]; !queued {
				e.sizeToken++
				group.measuring[entry.Path] = e.sizeToken
				group.queue = append(group.queue, queuedChild{info: info, token: e.sizeToken})
			}
		}
		setFolderSize(entry, known)
	}
	e.entries = SortEntries(e.entries, e.prefs.Sort)
	for group.running < childSizeWorkers && len(group.queue) > 0 {
		group.running++
		go e.measureChildren(folder, group)
	}
}

// ChildFolderSizes reports whether the shown Folder's child Folders are
// measured (the preference, on by default).
func (e *Explorer) ChildFolderSizes() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return !e.prefs.SkipChildFolderSizes
}

// SetChildFolderSizes saves the preference and applies it at once. Turning
// it off stops every child Folder scan, and the shown child Folders lose
// their size; turning it on measures the shown Folder's child Folders,
// using the sizes already known for the session. Listeners hear of the
// changed Size cells and the status.
func (e *Explorer) SetChildFolderSizes(ctx context.Context, on bool) error {
	changed := false
	err := e.changePreferences(ctx, func(prefs *Preferences) bool {
		if prefs.SkipChildFolderSizes == !on {
			return false
		}
		prefs.SkipChildFolderSizes = !on
		changed = true
		return true
	})
	if err != nil || !changed {
		return err
	}
	e.publishMu.Lock()
	e.mu.Lock()
	folder := e.folder
	if e.prefs.SkipChildFolderSizes {
		for other, group := range e.childSizes {
			if other != folder {
				e.dropGroupLocked(other)
				continue
			}
			if group.away != nil {
				group.away.Stop()
				group.away = nil
			}
			group.cancelled = true
			group.cancel()
			group.queue = nil
			group.measuring = make(map[string]uint64)
		}
	}
	group, shown := e.childSizes[folder]
	if !shown {
		e.mu.Unlock()
		e.publishMu.Unlock()
		return nil
	}
	if !e.prefs.SkipChildFolderSizes {
		group = e.shownGroupLocked(ctx, folder)
	}
	e.entries = append([]Entry(nil), e.entries...)
	e.markChildSizesLocked(folder, group)
	e.refreshSelectionLocked()
	update := FolderSizesUpdate{Folder: folder, Entries: e.entriesCopyLocked()}
	for _, entry := range update.Entries {
		if entry.Kind == FolderKind {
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
	e.publishStatusFor(folder)
	return nil
}

// setFolderSize shows a child Folder's measured size on its Entry. The
// Entry's own Size stays the listed size; selection totals read the
// measured one from its Metadata.
func setFolderSize(entry *Entry, known childSize) {
	entry.Metadata.FolderSize = known.state
	entry.Metadata.Size = known.size
	entry.SizeText = entry.Metadata.FieldText(SizeField)
}

func (e *Explorer) scheduleChildSizesAwayLocked(folder string) {
	group, ok := e.childSizes[folder]
	if !ok || group.cancelled || group.away != nil || e.groupTotalLocked(group).state != FolderSizeCalculating {
		return
	}
	group.awayGen++
	generation := group.awayGen
	group.away = e.clock.AfterFunc(e.grace, func() { e.dropChildSizes(folder, group, generation) })
}

// dropChildSizes ends a left Folder's child scans once its grace period has
// passed. Its total then reads "—", and showing it again measures its child
// Folders anew.
func (e *Explorer) dropChildSizes(folder string, group *childSizeGroup, generation uint64) {
	e.mu.Lock()
	if e.childSizes[folder] != group || group.awayGen != generation || e.folder == folder || group.cancelled {
		e.mu.Unlock()
		return
	}
	group.away = nil
	if e.groupTotalLocked(group).state != FolderSizeCalculating {
		e.mu.Unlock()
		return
	}
	group.cancelled = true
	group.cancel()
	e.mu.Unlock()
	e.publishStatusFor(folder)
}

// knownSizeLocked is a child Folder's cached size, or calculating while it
// is not known.
func (e *Explorer) knownSizeLocked(child string) childSize {
	if known, ok := e.folderSizes[child]; ok {
		return known
	}
	return childSize{state: FolderSizeCalculating}
}

// groupTotalLocked derives the Folder's own size from its Files and the
// cached sizes of its child Folders: calculating while any child is not
// known, and "—" once the measurement was cancelled. While the preference
// is off, a Folder with child Folders has no total.
func (e *Explorer) groupTotalLocked(group *childSizeGroup) childSize {
	if e.prefs.SkipChildFolderSizes {
		// Off: only a Folder without measured child Folders has a total.
		if len(group.children) > 0 {
			return childSize{state: FolderSizeOff}
		}
		return childSize{state: FolderSizeReady, size: group.files}
	}
	if group.cancelled {
		return childSize{state: FolderSizeCancelled}
	}
	total := childSize{state: FolderSizeReady, size: group.files}
	for _, child := range group.children {
		known := e.knownSizeLocked(child)
		switch {
		case known.state == FolderSizeCalculating:
			return childSize{state: FolderSizeCalculating}
		case known.state == FolderSizeReady:
			total.size += known.size
		}
	}
	return total
}

// shownTotal is a Folder's own finished total, when it was shown and its
// child Folders are all known.
func (e *Explorer) shownTotal(folder string) (childSize, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	group, ok := e.childSizes[folder]
	if !ok {
		return childSize{}, false
	}
	total := e.groupTotalLocked(group)
	return total, total.state == FolderSizeReady
}

// measureChildren is one worker of a group: it measures queued child
// Folders until the queue is empty or the group is dropped.
func (e *Explorer) measureChildren(folder string, group *childSizeGroup) {
	for {
		e.mu.Lock()
		if e.childSizes[folder] != group || group.cancelled || len(group.queue) == 0 {
			group.running--
			e.mu.Unlock()
			return
		}
		next := group.queue[0]
		group.queue = group.queue[1:]
		info, token := next.info, next.token
		child := info.Path
		if group.measuring[child] != token {
			// Invalidated, or measured again by a newer token.
			e.mu.Unlock()
			continue
		}
		e.mu.Unlock()

		group.statOnce.Do(func() {
			if stat, err := e.files.Stat(group.ctx, folder); err == nil {
				group.filesystem = stat.Filesystem
			}
		})
		var known childSize
		if group.filesystem != "" && info.Filesystem != "" && info.Filesystem != group.filesystem {
			// A mount point: measuring it would walk another filesystem,
			// which the Folder Size scan also skips.
			known = childSize{state: FolderSizeCancelled}
		} else if total, ok := e.shownTotal(child); ok {
			// The child Folder was shown and its own total is finished:
			// that is its size, so its subtree is not walked again.
			known = total
		} else if size, err := folderSize(group.ctx, e.files, path.Clean(child)); err != nil {
			// Unreadable child Folders are skipped like du -sx does; a
			// cancelled group is dropped below.
			known = childSize{state: FolderSizeCancelled}
		} else {
			known = childSize{state: FolderSizeReady, size: size}
		}

		e.mu.Lock()
		if e.childSizes[folder] != group || group.cancelled {
			group.running--
			e.mu.Unlock()
			return
		}
		if group.measuring[child] != token {
			e.mu.Unlock()
			continue
		}
		delete(group.measuring, child)
		e.folderSizes[child] = known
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
// applied when it is shown again. Status listeners hear of the new totals.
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
		if e.childSizes[folder] != group || e.folder != folder || group.cancelled {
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
				setFolderSize(&entries[i], e.knownSizeLocked(entries[i].Path))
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
		e.publishStatusFor(folder)
	}
}
