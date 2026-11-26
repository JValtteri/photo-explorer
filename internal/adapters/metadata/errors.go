package metadata

import "errors"

var (
	// ErrLibRawUnavailable means this build cannot supply LibRaw-normalised
	// values. Standard EXIF still works; RAW metadata fields stay blank.
	ErrLibRawUnavailable = errors.New("LibRaw-normalised metadata is unavailable in this build")
	// ErrNotRAW means the normalised fallback does not handle this extension.
	ErrNotRAW = errors.New("not a RAW Photo")
)
