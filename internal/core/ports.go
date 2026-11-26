// Package core holds Photo Explorer's domain types, ports and listing logic.
// It depends on no UI toolkit, no operating-system filesystem calls, no
// decoder libraries and no metadata decoder libraries.
package core

import (
	"context"
	"io"
	"time"
)

// FileSystem is the seam through which every browsed location is read. The
// local adapter implements it; future network adapters can do the same
// without changing core or UI code.
type FileSystem interface {
	// List returns the direct Entries of a Folder.
	List(ctx context.Context, folder string) ([]FileInfo, error)
	// Stat describes one Entry without reading its content.
	Stat(ctx context.Context, p string) (FileInfo, error)
	// Open opens one Entry for streaming reads. Callers close the reader.
	Open(ctx context.Context, p string) (io.ReadCloser, error)
	// Mkdir creates a child Folder inside a Folder.
	Mkdir(ctx context.Context, folder, name string) error
	// Create creates an empty child File inside a Folder.
	Create(ctx context.Context, folder, name string) error
	// Rename gives one Entry a new Name within its current Folder.
	Rename(ctx context.Context, p, newName string) error
	// Copy duplicates Entries into a destination Folder, including Folders.
	Copy(ctx context.Context, paths []string, destination string) error
	// Move relocates Entries into a destination Folder, including Folders.
	Move(ctx context.Context, paths []string, destination string) error
	// TrashAvailable reports whether one Entry can be sent to the XDG trash.
	TrashAvailable(ctx context.Context, p string) (bool, error)
	// Trash moves Entries to the XDG trash so the deletion is recoverable.
	Trash(ctx context.Context, paths []string) error
	// Delete permanently removes one Entry. It is only called after the user
	// has confirmed the permanent-delete warning because trash is unavailable.
	Delete(ctx context.Context, p string) error
}

// FileInfo is the filesystem-neutral description of one Entry. Created is
// zero when the filesystem does not expose a birth time; in particular, an
// inode change time is never presented as a creation time.
type FileInfo struct {
	Name        string
	Path        string
	IsFolder    bool
	Size        int64
	Created     time.Time
	Modified    time.Time
	Owner       string
	Permissions string
}

// MetadataReader is the seam through which Photo Metadata Fields are read.
// It takes only filesystem-neutral FileInfo values, so core never depends on
// an EXIF parser, LibRaw or OS filesystem calls. A failure leaves Metadata
// Fields blank; the caller reports it as a non-modal status message.
type MetadataReader interface {
	Read(ctx context.Context, file FileInfo) (Metadata, error)
}
