//go:build cgo && !ci

package metadata

import "github.com/jvaltteri/photo-explorer/internal/core"

// LibRawFallback exposes the native fallback so tests can exercise LibRaw
// directly; the Reader skips it when EXIF already supplies every field.
func LibRawFallback(files core.FileSystem) core.MetadataReader {
	return defaultMetadataFallback(files)
}
