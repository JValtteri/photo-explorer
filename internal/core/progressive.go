package core

import (
	"context"
	"errors"
)

// maxMetadataBatch caps how many read results are merged into one
// MetadataUpdate, so a UI applying a batch never stalls on a huge Folder.
const maxMetadataBatch = 64

// MetadataUpdate reports Photo metadata that arrived after a navigation
// command returned its Entries. Updates for one listing arrive in order; the
// last one has Done set. A listing whose Photos were all cached, or that has
// no Photos, publishes no updates.
type MetadataUpdate struct {
	// Folder is the Folder the listing belongs to.
	Folder string
	// Entries is the whole listing in the current sort order, with every
	// value read so far. It is the same list Explorer.Entries returns.
	Entries []Entry
	// Changed holds the Paths of Entries whose values changed in this batch,
	// including Folder Entries reclassified as Photo Folders.
	Changed []string
	// Status is the one-line metadata failure summary so far, as returned
	// by Explorer.Status.
	Status string
	// Problems holds the full text of the read failures in this batch only,
	// so each failure can be logged once.
	Problems []string
	// ProfileChanged is set on the one update that turned the Folder into a
	// Photo Folder, so CurrentProfile and VisibleFields now differ.
	ProfileChanged bool
	// Done marks the last update of the listing.
	Done bool
}

// OnMetadataChanged registers a listener for metadata arriving in the
// background. It returns an unsubscribe function. Listeners run on a core
// goroutine, outside the Explorer lock, and must hand the update to their UI
// thread rather than call navigation commands directly. An update is only
// published while its listing is the current one: once a navigation command
// starts, no update from an earlier listing is delivered.
func (e *Explorer) OnMetadataChanged(listener func(MetadataUpdate)) func() {
	e.mu.Lock()
	e.listenerGen++
	id := e.listenerGen
	e.metaListeners[id] = listener
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.metaListeners, id)
		e.mu.Unlock()
	}
}

// WaitForMetadata blocks until background metadata work has stopped, for the
// current listing and every listing it superseded, or until ctx is done.
func (e *Explorer) WaitForMetadata(ctx context.Context) error {
	e.mu.RLock()
	done := e.metaDone
	e.mu.RUnlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// pendingMetadata applies cached metadata to a fresh listing and returns the
// Photos that still need a read.
func (e *Explorer) pendingMetadata(infos []FileInfo, entries []Entry) []FileInfo {
	if e.metadata == nil {
		return nil
	}
	var reads []MetadataRead
	var pending []FileInfo
	for _, info := range photoInfos(infos) {
		if metadata, ok := e.metadata.Cached(info); ok {
			reads = append(reads, MetadataRead{File: info, Metadata: metadata})
		} else {
			pending = append(pending, info)
		}
	}
	applyReads(entries, reads, nil)
	return pending
}

// streamMetadata reads the pending Photos of listing gen in the background
// and publishes the results in batches. It stops when the listing is
// superseded, whose cancel also stops the workers.
func (e *Explorer) streamMetadata(ctx context.Context, cancel context.CancelFunc, gen uint64, pending []FileInfo, previous <-chan struct{}, done chan struct{}) {
	results := e.metadata.Stream(ctx, pending)
	defer func() {
		// Stop the workers and wait for them, so done means no goroutine of
		// this listing is left; then wait for earlier listings likewise.
		cancel()
		for range results {
		}
		if previous != nil {
			<-previous
		}
		close(done)
	}()
	for {
		read, ok := <-results
		batch := []MetadataRead{read}
		finished := !ok
		if finished {
			batch = nil
		}
	drain:
		for !finished && len(batch) < maxMetadataBatch {
			select {
			case next, more := <-results:
				if !more {
					finished = true
					break drain
				}
				batch = append(batch, next)
			default:
				break drain
			}
		}
		if !e.publishMetadata(gen, batch, finished) || finished {
			return
		}
	}
}

// publishMetadata merges one batch into the current Entries, re-sorts them
// and notifies listeners. It reports false when listing gen is stale.
func (e *Explorer) publishMetadata(gen uint64, batch []MetadataRead, done bool) bool {
	e.publishMu.Lock()
	defer e.publishMu.Unlock()
	e.mu.Lock()
	if e.listGen != gen {
		e.mu.Unlock()
		return false
	}
	entries := append([]Entry(nil), e.entries...)
	changed := make(map[string]bool)
	var problems []string
	for _, read := range batch {
		if errors.Is(read.Err, context.Canceled) {
			continue
		}
		problems = append(problems, applyReads(entries, []MetadataRead{read}, changed)...)
	}
	e.problems = append(e.problems, problems...)
	profileChanged := false
	if !e.folderIsPhoto && folderHasPhotoMetadata(entries) {
		profileChanged = true
		e.folderIsPhoto = true
		for _, entry := range entries {
			if entry.Kind == FolderKind {
				changed[entry.Path] = true
			}
		}
		classifyEntries(entries)
	}
	e.entries = SortEntries(entries, e.prefs.Sort)
	e.refreshSelectionLocked()
	update := MetadataUpdate{
		Folder:         e.folder,
		Entries:        e.entriesCopyLocked(),
		Status:         metadataStatus(len(e.problems)),
		Problems:       problems,
		ProfileChanged: profileChanged,
		Done:           done,
	}
	for _, entry := range update.Entries {
		if changed[entry.Path] {
			update.Changed = append(update.Changed, entry.Path)
		}
	}
	listeners := make([]func(MetadataUpdate), 0, len(e.metaListeners))
	for _, listener := range e.metaListeners {
		listeners = append(listeners, listener)
	}
	e.mu.Unlock()
	for _, listener := range listeners {
		listener(update)
	}
	return true
}

// refreshSelectionLocked replaces the selected Entries with their current
// values, keeping the selection by Path.
func (e *Explorer) refreshSelectionLocked() {
	if len(e.selection) == 0 {
		return
	}
	byPath := make(map[string]Entry, len(e.entries))
	for _, entry := range e.entries {
		byPath[entry.Path] = entry
	}
	for i, selected := range e.selection {
		if entry, ok := byPath[selected.Path]; ok {
			e.selection[i] = entry
		}
	}
}
