package core

import "context"

// PreviewMode selects how a Photo's preview is produced. Embedded is the
// camera-rendered JPEG already stored in the Photo. Developed is the explicit
// on-demand RAW development introduced by a later adapter; defining it here
// keeps the port stable for that addition.
type PreviewMode string

const (
	// PreviewEmbedded is the camera-rendered JPEG, used for every focused Photo.
	PreviewEmbedded PreviewMode = "embedded"
	// PreviewDeveloped is an explicit true RAW development of a RAW Photo.
	PreviewDeveloped PreviewMode = "developed"
)

// PreviewRequest is the filesystem-neutral request passed to a Previewer. A
// zero Mode means PreviewEmbedded.
type PreviewRequest struct {
	File FileInfo
	Mode PreviewMode
}

// RequestedMode resolves the zero Mode to the embedded default.
func (r PreviewRequest) RequestedMode() PreviewMode {
	if r.Mode == "" {
		return PreviewEmbedded
	}
	return r.Mode
}

// PreviewImage is an encoded preview produced by a Previewer. Data holds the
// encoded bytes, so core and UI never decode images or call decoder libraries.
type PreviewImage struct {
	Data     []byte
	MIMEType string
	Mode     PreviewMode
}

// Previewer is the seam through which previews are produced. Core and UI
// depend only on this port; the local adapter owns all image decoding and
// filesystem access.
type Previewer interface {
	Render(ctx context.Context, request PreviewRequest) (PreviewImage, error)
}
