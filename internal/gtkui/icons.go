package gtkui

import (
	"github.com/diamondburned/gotk4/pkg/gio/v2"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// folderContentType is the shared-mime-info type GIO maps to the theme's
// folder icon.
const folderContentType = "inode/directory"

// contentTypeFor guesses an Entry's content type from its Name alone, so no
// File is opened (cheap on GVfs mounts). Folders are always inode/directory.
func contentTypeFor(e core.Entry) string {
	if e.Kind == core.FolderKind {
		return folderContentType
	}
	_, ct := gio.ContentTypeGuess(e.Name, nil)
	return ct
}
