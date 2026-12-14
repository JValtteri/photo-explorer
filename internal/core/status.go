package core

import "fmt"

// StatusKind distinguishes the two summaries shown in the status bar.
type StatusKind string

const (
	// StatusSelection summarises the Entries the user has selected.
	StatusSelection StatusKind = "selection"
	// StatusFolder summarises the current Folder when nothing is selected.
	StatusFolder StatusKind = "folder"
)

// FolderSizeState describes how the current Folder's total size is known.
type FolderSizeState string

const (
	// FolderSizeCalculating means the total is not known yet.
	FolderSizeCalculating FolderSizeState = "calculating"
	// FolderSizeReady means the background scan has finished.
	FolderSizeReady FolderSizeState = "ready"
	// FolderSizeCancelled means the scan was interrupted and no total is shown.
	FolderSizeCancelled FolderSizeState = "cancelled"
	// FolderSizeLink marks a child Folder that is a symbolic link: it is
	// not followed, so it has no size.
	FolderSizeLink FolderSizeState = "link"
	// FolderSizeOff marks a child Folder that is not measured because the
	// preference is off, and a Folder total that is then unknown: it shows
	// no size.
	FolderSizeOff FolderSizeState = "off"
)

const (
	// CalculatingText is shown while a Folder total is unknown.
	CalculatingText = "calculating…"
	// CancelledSizeText replaces a Folder total whose scan was cancelled.
	CancelledSizeText = "—"
	// AtLeastPrefix starts a selection total that is still calculating.
	AtLeastPrefix = "≥ "
)

// StatusBar is the view model rendered by the bottom status bar.
type StatusBar struct {
	Folder   string
	Kind     StatusKind
	Count    int
	Size     int64
	SizeText string
	// FolderSize tells whether Size is complete: for a selection it is
	// calculating while any selected Folder's size is still unknown, and
	// Size then holds the sizes known so far.
	FolderSize FolderSizeState
	Text       string
}

// SetSelection selects the Entries with the given Paths, replacing any prior
// selection. Paths that are not currently shown Entries are ignored. It returns
// the selected Entries in the order of the supplied Paths.
func (e *Explorer) SetSelection(paths []string) []Entry {
	e.mu.Lock()
	byPath := make(map[string]Entry, len(e.entries))
	for _, entry := range e.entries {
		byPath[entry.Path] = entry
	}
	selected := make([]Entry, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if seen[p] {
			continue
		}
		entry, ok := byPath[p]
		if !ok {
			continue
		}
		seen[p] = true
		selected = append(selected, entry)
	}
	e.selection = selected
	e.mu.Unlock()
	e.publishCurrentStatus()
	return append([]Entry(nil), selected...)
}

// Selection returns the currently selected Entries.
func (e *Explorer) Selection() []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Entry(nil), e.selection...)
}

// OnStatusChanged registers a listener for status-bar changes. It returns an
// unsubscribe function. Listeners are called with a snapshot after the state
// changes, outside the Explorer lock.
func (e *Explorer) OnStatusChanged(listener func(StatusBar)) func() {
	e.mu.Lock()
	e.listenerGen++
	id := e.listenerGen
	e.listeners[id] = listener
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.listeners, id)
		e.mu.Unlock()
	}
}

// StatusSummary returns a snapshot of what the status bar should show now.
// Explorer.Status remains the non-modal metadata message from folder listings.
func (e *Explorer) StatusSummary() StatusBar {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.statusLocked()
}

// StatusFor returns the Folder summary for a known Folder, even when it is not
// the Folder currently shown. This makes a cancelled scan observable while the
// user is browsing elsewhere.
func (e *Explorer) StatusFor(folder string) StatusBar {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.statusForLocked(folder)
}

func (e *Explorer) publishCurrentStatus() {
	e.publishStatusFor("")
}

// publishStatusFor notifies listeners when folder is the current Folder, or
// unconditionally when folder is empty.
func (e *Explorer) publishStatusFor(folder string) {
	e.mu.Lock()
	if folder != "" && folder != e.folder {
		e.mu.Unlock()
		return
	}
	status := e.statusLocked()
	listeners := make([]func(StatusBar), 0, len(e.listeners))
	for _, listener := range e.listeners {
		listeners = append(listeners, listener)
	}
	e.mu.Unlock()
	for _, listener := range listeners {
		listener(status)
	}
}

func (e *Explorer) statusLocked() StatusBar {
	return e.statusForLocked(e.folder)
}

func (e *Explorer) statusForLocked(folder string) StatusBar {
	if folder == e.folder && len(e.selection) > 0 {
		return e.selectionStatusLocked(folder)
	}
	state := FolderSizeCalculating
	if e.prefs.SkipChildFolderSizes {
		state = FolderSizeOff
	}
	var size int64
	if group, ok := e.childSizes[folder]; ok {
		total := e.groupTotalLocked(group)
		state, size = total.state, total.size
	}
	// The Folder's size as a child of its parent is its total, so a
	// cached one stands in until its own child Folders are all known.
	if cached, ok := e.folderSizes[folder]; ok && state != FolderSizeReady && cached.state == FolderSizeReady {
		state, size = cached.state, cached.size
	}
	sizeText := CalculatingText
	switch state {
	case FolderSizeReady:
		sizeText = FormatSize(size)
	case FolderSizeCancelled:
		sizeText = CancelledSizeText
	case FolderSizeOff:
		sizeText = ""
	}
	count := e.folderCounts[folder]
	text := entryCountText(count)
	if sizeText != "" {
		text += ", " + sizeText
	}
	return StatusBar{
		Folder:     folder,
		Kind:       StatusFolder,
		Count:      count,
		Size:       size,
		SizeText:   sizeText,
		FolderSize: state,
		Text:       text,
	}
}

// selectionStatusLocked totals the selected Entries. A selected Folder counts
// with its measured size; one still being measured makes the total a lower
// bound, and a linked, unreadable, other-filesystem or unmeasured (the
// preference is off) Folder counts as 0.
func (e *Explorer) selectionStatusLocked(folder string) StatusBar {
	var total int64
	state := FolderSizeReady
	for _, entry := range e.selection {
		switch entry.Metadata.FolderSize {
		case "":
			total += entry.Size
		case FolderSizeReady:
			total += entry.Metadata.Size
		case FolderSizeCalculating:
			state = FolderSizeCalculating
		}
	}
	sizeText := FormatSize(total)
	if state == FolderSizeCalculating {
		sizeText = CalculatingText
		if total > 0 {
			sizeText = AtLeastPrefix + FormatSize(total) + ", " + CalculatingText
		}
	}
	return StatusBar{
		Folder:     folder,
		Kind:       StatusSelection,
		Count:      len(e.selection),
		Size:       total,
		SizeText:   sizeText,
		FolderSize: state,
		Text:       fmt.Sprintf("%d selected, %s", len(e.selection), sizeText),
	}
}

func entryCountText(count int) string {
	if count == 1 {
		return "1 Entry"
	}
	return fmt.Sprintf("%d Entries", count)
}
