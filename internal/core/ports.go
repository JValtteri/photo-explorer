// Package core holds Photo Explorer's domain types, ports and listing logic.
// It depends on no UI toolkit, no operating-system filesystem calls and no
// decoder libraries.
package core

import "context"

// FileSystem is the seam through which every browsed location is read. The
// local adapter implements it; future network adapters can do the same
// without changing core or UI code.
type FileSystem interface {
	// List returns the direct Entries of a Folder.
	List(ctx context.Context, folder string) ([]FileInfo, error)
}

// FileInfo is the filesystem-neutral description of one Entry.
type FileInfo struct {
	Name     string
	Path     string
	IsFolder bool
	Size     int64
}
