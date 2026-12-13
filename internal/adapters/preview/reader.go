// Package preview implements the core.Previewer port. By default it returns a
// camera-embedded JPEG: the stored JPEG of an ordinary Photo, or the largest
// valid embedded JPEG found in a camera RAW Photo. RAW development is an
// explicit mode supplied by an optional developer adapter.
package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"path"
	"strings"

	"golang.org/x/image/webp"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

const (
	// maxPreviewBytes bounds how much of a Photo is examined. Embedded JPEGs
	// and ordinary images live at the start of the supported formats.
	maxPreviewBytes   = 64 << 20
	maxJPEGCandidates = 16
	jpegQuality       = 85
)

var (
	// ErrDevelopmentUnavailable means no RAW developer was supplied to the
	// adapter. Ticket 08 supplies one through WithDeveloper.
	ErrDevelopmentUnavailable = errors.New("RAW development is not available in this build")
	// ErrUnsupportedPreview means the Photo has no preview this adapter can
	// produce. Core turns it into a placeholder and a non-modal status.
	ErrUnsupportedPreview = errors.New("unsupported Photo preview")
)

// Adapter is the local Previewer. It reads Photo bytes through the
// FileSystem port and produces an encoded JPEG; it never exposes a decoded
// image to core or UI. Successful previews are downscaled to at most maxEdge
// pixels on the long edge and cached in an LRU bounded by entries and bytes.
type Adapter struct {
	files        core.FileSystem
	developer    core.Previewer
	maxEdge      int
	cacheEntries int
	cacheBytes   int64
	cache        *thumbnailCache
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithDeveloper supplies a Previewer for PreviewDeveloped requests. With no
// developer, such a request fails without disturbing the embedded preview.
func WithDeveloper(developer core.Previewer) Option {
	return func(a *Adapter) { a.developer = developer }
}

// WithCacheEntries overrides the bounded LRU cache size. It is primarily used
// by adapter tests to observe eviction without holding many fixtures.
func WithCacheEntries(entries int) Option {
	return func(a *Adapter) { a.cacheEntries = entries }
}

// WithCacheBytes overrides the total size of encoded previews the cache may
// hold.
func WithCacheBytes(bytes int64) Option {
	return func(a *Adapter) { a.cacheBytes = bytes }
}

// WithMaxEdge overrides DefaultMaxEdge, the longest edge in pixels of a
// cached preview. Smaller images are never upscaled.
func WithMaxEdge(pixels int) Option {
	return func(a *Adapter) { a.maxEdge = pixels }
}

// New creates a preview Adapter that serves embedded JPEGs through the
// injected FileSystem port.
func New(files core.FileSystem, options ...Option) *Adapter {
	adapter := &Adapter{
		files:        files,
		maxEdge:      DefaultMaxEdge,
		cacheEntries: DefaultCacheEntries,
		cacheBytes:   DefaultCacheBytes,
	}
	for _, option := range options {
		option(adapter)
	}
	adapter.cache = newThumbnailCache(adapter.cacheEntries, adapter.cacheBytes)
	return adapter
}

var _ core.Previewer = (*Adapter)(nil)

// Render returns an encoded preview for one Photo. The zero Mode requests the
// embedded JPEG. A failure leaves the caller to show a placeholder and report
// a non-modal status message.
func (a *Adapter) Render(ctx context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	if err := ctx.Err(); err != nil {
		return core.PreviewImage{}, err
	}
	mode := request.RequestedMode()
	if mode == core.PreviewDeveloped && a.developer == nil {
		return core.PreviewImage{}, ErrDevelopmentUnavailable
	}
	if mode != core.PreviewEmbedded && mode != core.PreviewDeveloped {
		return core.PreviewImage{}, fmt.Errorf("unsupported preview mode %q", mode)
	}
	if a.files == nil {
		return core.PreviewImage{}, fmt.Errorf("preview FileSystem is not configured for %q", request.File.Path)
	}
	info, err := a.files.Stat(ctx, request.File.Path)
	if err != nil {
		return core.PreviewImage{}, fmt.Errorf("stat Photo %q: %w", request.File.Path, err)
	}
	key := cacheKey{
		Path:     request.File.Path,
		Size:     info.Size,
		Modified: info.Modified.UnixNano(),
		Mode:     mode,
	}
	if cached, ok := a.cache.get(key); ok {
		return cached, nil
	}

	var image core.PreviewImage
	if mode == core.PreviewDeveloped {
		image, err = a.developer.Render(ctx, core.PreviewRequest{File: request.File, Mode: mode})
		if err != nil {
			return core.PreviewImage{}, fmt.Errorf("develop RAW Photo %s: %w", request.File.Name, err)
		}
		image.Mode = mode
		// A developer may return a full-size image; the same limit applies.
		if image.MIMEType == "image/jpeg" {
			image.Data, err = limitJPEG(image.Data, a.maxEdge)
			if err != nil {
				return core.PreviewImage{}, fmt.Errorf("developed preview of %s: %w", request.File.Name, err)
			}
		}
	} else {
		data, err := readPhoto(ctx, a.files, request.File.Path)
		if err != nil {
			return core.PreviewImage{}, err
		}
		encoded, err := embeddedJPEG(request.File.Name, data, a.maxEdge)
		if err != nil {
			return core.PreviewImage{}, err
		}
		image = core.PreviewImage{Data: encoded, MIMEType: "image/jpeg", Mode: core.PreviewEmbedded}
	}
	a.cache.put(key, image)
	return cloneImage(image), nil
}

// embeddedJPEG returns the Photo's own JPEG for ordinary images, or the
// largest decodable embedded JPEG for a camera RAW container, rotated upright
// by the Photo's EXIF Orientation and downscaled to maxEdge. Ordinary JPEGs use
// their own tag; RAW previews use the RAW container's main Orientation.
// Developed previews never pass through here: LibRaw already applies
// orientation (UserFlip -1). Each Photo is decoded once and encoded at most
// once; a JPEG that is upright and small enough keeps its original bytes.
func embeddedJPEG(name string, data []byte, maxEdge int) ([]byte, error) {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	switch ext {
	case "jpg", "jpeg":
		decoded, consumed, err := decodeJPEG(data)
		if err != nil {
			return nil, fmt.Errorf("decode JPEG Photo %s: %w", name, err)
		}
		if decoded.Bounds().Empty() {
			return nil, fmt.Errorf("JPEG Photo %s has no pixels", name)
		}
		return finishPreview(data[:consumed], decoded, jpegOrientation(data), maxEdge)
	case "png", "gif", "webp", "cr2", "cr3", "nef", "arw", "dng", "raf", "rw2", "orf", "pef":
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedPreview, name)
	}
	if core.IsRawName(name) {
		embedded, decoded, err := largestEmbeddedJPEG(data)
		if err != nil {
			return nil, err
		}
		return finishPreview(embedded, decoded, rawOrientation(data), maxEdge)
	}
	decoded, err := decodeOrdinary(name, ext, data)
	if err != nil {
		return nil, err
	}
	return finishPreview(nil, decoded, orientationNormal, maxEdge)
}

// largestEmbeddedJPEG scans a RAW container for JPEG SOI markers and keeps the
// largest marker that decodes as a JPEG, returning its bytes and decoded
// image. The scan avoids any RAW decoder in
// this adapter; ticket 08 adds true RAW development separately.
func largestEmbeddedJPEG(data []byte) ([]byte, image.Image, error) {
	marker := []byte{0xff, 0xd8, 0xff}
	var (
		best        []byte
		bestDecoded image.Image
	)
	offset := 0
	for attempts := 0; attempts < maxJPEGCandidates; attempts++ {
		index := bytes.Index(data[offset:], marker)
		if index < 0 {
			break
		}
		start := offset + index
		offset = start + len(marker)
		decoded, consumed, err := decodeJPEG(data[start:])
		if err != nil || decoded.Bounds().Empty() || consumed <= len(marker) {
			continue
		}
		if consumed > len(best) {
			best = data[start : start+consumed]
			bestDecoded = decoded
		}
	}
	if best == nil {
		return nil, nil, fmt.Errorf("%w: no embedded JPEG in RAW Photo", ErrUnsupportedPreview)
	}
	return best, bestDecoded, nil
}

func decodeJPEG(data []byte) (image.Image, int, error) {
	reader := bytes.NewReader(data)
	decoded, err := jpeg.Decode(reader)
	if err != nil {
		return nil, 0, err
	}
	return decoded, len(data) - reader.Len(), nil
}

func decodeOrdinary(name string, ext string, data []byte) (image.Image, error) {
	var (
		decoded image.Image
		err     error
	)
	switch ext {
	case "png":
		decoded, err = png.Decode(bytes.NewReader(data))
	case "gif":
		decoded, err = gif.Decode(bytes.NewReader(data))
	case "webp":
		decoded, err = webp.Decode(bytes.NewReader(data))
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedPreview, name)
	}
	if err != nil {
		return nil, fmt.Errorf("decode Photo %s: %w", name, err)
	}
	return decoded, nil
}

func encodeJPEG(decoded image.Image) ([]byte, error) {
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, decoded, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode JPEG preview: %w", err)
	}
	return buffer.Bytes(), nil
}

func readPhoto(ctx context.Context, files core.FileSystem, location string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, err := files.Open(ctx, location)
	if err != nil {
		return nil, fmt.Errorf("open Photo %q: %w", location, err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxPreviewBytes))
	if err != nil {
		return nil, fmt.Errorf("read Photo %q: %w", location, err)
	}
	return data, nil
}
