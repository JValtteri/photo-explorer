package core

import (
	"context"
	"errors"
	"strings"
)

var (
	// ErrInvalidName means a requested Entry name cannot name one Entry.
	ErrInvalidName = errors.New("invalid Entry name")
	// ErrDeleteCancelled means the user declined a permanent deletion.
	ErrDeleteCancelled = errors.New("permanent deletion cancelled")
	// ErrDragOutUnsupported means a drop had no Folder inside the app as its
	// destination. Dragging Entries out to other applications is not a v1
	// feature; no filesystem command is issued for such a gesture.
	ErrDragOutUnsupported = errors.New("dragging Entries out of the app is not implemented")
)

// PermanentDeleteWarning is shown when XDG trash cannot be used. It must be
// confirmed before any Entry is deleted permanently.
const PermanentDeleteWarning = "XDG trash is unavailable: deletion will be permanent. Delete anyway?"

// DeleteConfirmation asks the user to confirm a permanent deletion. A false
// result cancels the operation without changing the filesystem.
type DeleteConfirmation func(warning string, paths []string) bool

// DropIntent is the toolkit-neutral description of a completed drag and drop.
// SourcePaths are Entries inside the app for an internal drag, or paths
// supplied by the desktop for an external drop. Destination is a Folder inside
// the app. Copy selects a Ctrl-drag or an import instead of a move.
type DropIntent struct {
	SourcePaths []string
	Destination string
	Copy        bool
	External    bool
}

// Drop turns a drag and drop intent into the same operation command the
// context menu uses, then returns the refreshed detail view.
func (e *Explorer) Drop(ctx context.Context, intent DropIntent) ([]Entry, error) {
	if intent.Destination == "" {
		return nil, ErrDragOutUnsupported
	}
	if intent.Copy || intent.External {
		return e.Copy(ctx, intent.SourcePaths, intent.Destination)
	}
	return e.Move(ctx, intent.SourcePaths, intent.Destination)
}

// CreateFolder creates a child Folder of the current Folder and returns the
// refreshed detail view.
func (e *Explorer) CreateFolder(ctx context.Context, name string) ([]Entry, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	if err := e.files.Mkdir(ctx, e.CurrentFolder(), name); err != nil {
		return nil, err
	}
	return e.Refresh(ctx)
}

// CreateFile creates an empty child File of the current Folder and returns the
// refreshed detail view.
func (e *Explorer) CreateFile(ctx context.Context, name string) ([]Entry, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	if err := e.files.Create(ctx, e.CurrentFolder(), name); err != nil {
		return nil, err
	}
	return e.Refresh(ctx)
}

// Rename gives one Entry a new Name in place and returns the refreshed detail
// view. The Entry is identified by the Path shown in the detail view.
func (e *Explorer) Rename(ctx context.Context, p, newName string) ([]Entry, error) {
	if err := validateName(newName); err != nil {
		return nil, err
	}
	if err := e.files.Rename(ctx, p, newName); err != nil {
		return nil, err
	}
	return e.Refresh(ctx)
}

// Copy duplicates the selected Entries into a destination Folder and returns
// the refreshed detail view of the current Folder.
func (e *Explorer) Copy(ctx context.Context, paths []string, destination string) ([]Entry, error) {
	if len(paths) == 0 || destination == "" {
		return e.Refresh(ctx)
	}
	if err := e.files.Copy(ctx, paths, destination); err != nil {
		return nil, err
	}
	return e.Refresh(ctx)
}

// Move relocates the selected Entries into a destination Folder and returns
// the refreshed detail view of the current Folder.
func (e *Explorer) Move(ctx context.Context, paths []string, destination string) ([]Entry, error) {
	if len(paths) == 0 || destination == "" {
		return e.Refresh(ctx)
	}
	if err := e.files.Move(ctx, paths, destination); err != nil {
		return nil, err
	}
	return e.Refresh(ctx)
}

// Delete sends every selected Entry that can be trashed to the XDG trash.
// Entries whose trash is unavailable are permanently deleted only after the
// user confirms a warning that names those Entries; without confirmation
// nothing is changed. The permanent Delete port is the only non-trash path.
func (e *Explorer) Delete(ctx context.Context, paths []string, confirm DeleteConfirmation) ([]Entry, error) {
	if len(paths) == 0 {
		return e.Refresh(ctx)
	}

	trashable := make([]string, 0, len(paths))
	permanent := make([]string, 0)
	for _, p := range paths {
		ok, err := e.files.TrashAvailable(ctx, p)
		if err != nil || !ok {
			permanent = append(permanent, p)
		} else {
			trashable = append(trashable, p)
		}
	}

	// A mixed selection is split by capability: trashable Entries keep their
	// recoverable path, and only the Entries that cannot be trashed need a
	// permanent-delete confirmation. Cancelling that warning changes nothing.
	if len(permanent) > 0 {
		if confirm == nil || !confirm(PermanentDeleteWarning, append([]string(nil), permanent...)) {
			return nil, ErrDeleteCancelled
		}
	}
	if len(trashable) > 0 {
		if err := e.files.Trash(ctx, trashable); err != nil {
			return nil, err
		}
	}
	for _, p := range permanent {
		if err := e.files.Delete(ctx, p); err != nil {
			return nil, err
		}
	}
	return e.Refresh(ctx)
}

// Refresh relists the current Folder so the detail view shows the result of an
// operation. It keeps the Folder and the navigation history unchanged.
func (e *Explorer) Refresh(ctx context.Context) ([]Entry, error) {
	folder := e.CurrentFolder()
	e.forgetFolderSize(folder)
	return e.runList(ctx, folder, listRefresh)
}

func validateName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/`) {
		return ErrInvalidName
	}
	return nil
}
