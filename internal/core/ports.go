// Package core holds Photo Explorer's domain types, ports and listing logic.
// It depends on no UI toolkit, no operating-system filesystem calls, no
// decoder libraries and no metadata decoder libraries.
package core

import (
	"context"
	"time"
)

// FileSystem is the seam through which every browsed location is read. The
// local adapter implements it; future network adapters can do the same
// without changing core or UI code.
type FileSystem interface {
	// List returns the direct Entries of a Folder.
	List(ctx context.Context, folder string) ([]FileInfo, error)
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
