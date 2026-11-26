package core

import (
	"fmt"
	"path"
	"strings"
)

// Kind distinguishes the two kinds of Entry shown in the detail view.
type Kind string

const (
	// FolderKind is an Entry that contains other Entries.
	FolderKind Kind = "Folder"
	// FileKind is an Entry that holds data rather than other Entries.
	FileKind Kind = "File"
)

// Entry is one File or Folder displayed in the detail view. Size is the
// canonical byte count; SizeText is its human-readable display form. Type is
// derived from the extension, as specified for v1.
type Entry struct {
	Name     string
	Path     string
	Kind     Kind
	Type     string
	Size     int64
	SizeText string

	// Metadata holds all fifteen Metadata Fields for this Entry.
	Metadata Metadata

	// IsPhotoFolder marks a Folder containing at least one Photo whose
	// metadata was read successfully. It is false for Files.
	IsPhotoFolder bool
}

var photoTypes = map[string]string{
	"jpg":  "JPEG Photo",
	"jpeg": "JPEG Photo",
	"png":  "PNG Photo",
	"webp": "WebP Photo",
	"gif":  "GIF Photo",
}

var rawExtensions = map[string]bool{
	"cr2": true, "cr3": true, "nef": true, "arw": true, "dng": true,
	"raf": true, "rw2": true, "orf": true, "pef": true,
}

var fileTypes = map[string]string{
	"txt":  "Text File",
	"md":   "Markdown File",
	"pdf":  "PDF File",
	"json": "JSON File",
}

// TypeName derives a human-readable Type from an Entry's extension. Folders
// have no extension and are always reported as "Folder".
func TypeName(info FileInfo) string {
	if info.IsFolder {
		return string(FolderKind)
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(info.Name), "."))
	if ext == "" {
		return string(FileKind)
	}
	if name, ok := photoTypes[ext]; ok {
		return name
	}
	if rawExtensions[ext] {
		return strings.ToUpper(ext) + " Photo"
	}
	if name, ok := fileTypes[ext]; ok {
		return name
	}
	return strings.ToUpper(ext) + " File"
}

// FormatSize renders a byte count using binary units.
func FormatSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size) / 1024
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB"} {
		if value < 1024 || unit == "PiB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return ""
}
