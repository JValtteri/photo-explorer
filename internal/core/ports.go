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
//
// Content reads come in two shapes. Open streams an Entry from its start and
// suits callers that read a short prefix or the whole File. OpenRandom gives
// positioned reads (io.ReaderAt) plus the content size, so preview and
// metadata adapters can fetch only the byte ranges they need from a large RAW
// Photo: a header, an IFD chain, then one embedded preview.
//
// What a network adapter must support efficiently:
//   - Stat and List without reading content.
//   - Open as one sequential read from offset 0 (SFTP read stream, WebDAV GET).
//   - OpenRandom with ReadAt at arbitrary offsets and small lengths, each
//     costing roughly one round trip and only the requested bytes: an SFTP
//     read at an offset, or a WebDAV GET with an HTTP Range header. Size must
//     be known when OpenRandom returns (from the open handle, a stat or a HEAD
//     request) so callers can locate trailers and bound reads without a probe.
//     A server without Range support may fall back to buffering the whole File,
//     at the cost of the bandwidth this shape is meant to save.
//
// Callers of OpenRandom should prefer a few larger ReadAt calls over many tiny
// ones, since each call may be a network round trip; adapters may add a small
// read-ahead cache but are not required to.
type FileSystem interface {
	// List returns the direct Entries of a Folder.
	List(ctx context.Context, folder string) ([]FileInfo, error)
	// Stat describes one Entry without reading its content.
	Stat(ctx context.Context, p string) (FileInfo, error)
	// Open opens one Entry for streaming reads. Callers close the reader.
	Open(ctx context.Context, p string) (io.ReadCloser, error)
	// OpenRandom opens one File for positioned reads. Callers close it.
	// ReadAt takes no context, so a caller cancels an in-flight read by
	// closing the RandomReader; network adapters must let Close abort it.
	OpenRandom(ctx context.Context, p string) (RandomReader, error)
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

// RandomReader is an open File that supports positioned reads. ReadAt follows
// io.ReaderAt: it may be called concurrently and reports io.EOF when a read
// reaches the end of the content. Size is the content length in bytes as seen
// when the File was opened.
type RandomReader interface {
	io.ReaderAt
	io.Closer
	Size() int64
}

// ReadUpTo reads a File's content from offset 0, stopping after limit bytes.
// It allocates once from Size instead of growing a buffer, and is the
// random-access replacement for io.ReadAll over a limited stream.
func ReadUpTo(r RandomReader, limit int64) ([]byte, error) {
	n := r.Size()
	if n < 0 {
		n = 0
	}
	if limit >= 0 && n > limit {
		n = limit
	}
	data := make([]byte, n)
	read, err := r.ReadAt(data, 0)
	if err == io.EOF {
		// The File shrank after it was opened; keep what was there.
		err = nil
	}
	return data[:read], err
}

// FileInfo is the filesystem-neutral description of one Entry. Created is
// zero when the filesystem does not expose a birth time; in particular, an
// inode change time is never presented as a creation time.
//
// IsSymlink marks an Entry reached through a symbolic link; a link to a
// Folder still has IsFolder set so it can be opened. Filesystem is an opaque
// identifier of the filesystem the Entry lives on, empty when unknown; Folder
// size scans use both to stay on the measured Folder's own tree.
type FileInfo struct {
	Name        string
	Path        string
	IsFolder    bool
	IsSymlink   bool
	Filesystem  string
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
