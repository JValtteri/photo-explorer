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

// Delete sends the selected Entries to the XDG trash. When trash is
// unavailable it asks for confirmation of the permanent deletion; without a
// confirmation nothing is deleted. The permanent Delete port is the only
// non-trash deletion path and is reached only after that confirmation.
func (e *Explorer) Delete(ctx context.Context, paths []string, confirm DeleteConfirmation) ([]Entry, error) {
	if len(paths) == 0 {
		return e.Refresh(ctx)
	}

	trashAvailable := true
	for _, p := range paths {
		ok, err := e.files.TrashAvailable(ctx, p)
		if err != nil || !ok {
			trashAvailable = false
			break
		}
	}

	if !trashAvailable {
		if confirm == nil || !confirm(PermanentDeleteWarning, append([]string(nil), paths...)) {
			return nil, ErrDeleteCancelled
		}
		for _, p := range paths {
			if err := e.files.Delete(ctx, p); err != nil {
				return nil, err
			}
		}
	} else if err := e.files.Trash(ctx, paths); err != nil {
		return nil, err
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
