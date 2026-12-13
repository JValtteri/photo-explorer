package preview

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
)

// DefaultMaxEdge is the longest edge, in pixels, of a cached preview. It
// covers a large preview panel on a HiDPI screen; larger embedded JPEGs,
// ordinary Photos and developed RAWs are downscaled to it before caching.
const DefaultMaxEdge = 2048

// Downscale returns img scaled down so neither edge exceeds maxEdge, keeping
// its aspect ratio. Images that already fit, and a non-positive maxEdge,
// return img unchanged: previews are never upscaled.
func Downscale(img image.Image, maxEdge int) image.Image {
	b := img.Bounds()
	if fits(b.Dx(), b.Dy(), maxEdge) {
		return img
	}
	w, h := scaledSize(b.Dx(), b.Dy(), maxEdge)
	// Halve with ApproxBiLinear, which at exactly 2:1 averages each 2x2
	// block, while the result still covers the target; a full-size CatmullRom
	// pass costs over a second on a 20 MP preview. The last step, at less
	// than 2:1, runs BiLinear on the already reduced image.
	src, srcBounds := img, b
	for srcBounds.Dx()/2 >= w && srcBounds.Dy()/2 >= h {
		half := image.NewRGBA(image.Rect(0, 0, srcBounds.Dx()/2, srcBounds.Dy()/2))
		draw.ApproxBiLinear.Scale(half, half.Bounds(), src, srcBounds, draw.Src, nil)
		src, srcBounds = half, half.Bounds()
	}
	dest := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dest, dest.Bounds(), src, srcBounds, draw.Src, nil)
	return dest
}

func fits(width, height, maxEdge int) bool {
	return maxEdge <= 0 || (width <= maxEdge && height <= maxEdge)
}

func scaledSize(width, height, maxEdge int) (int, int) {
	if width >= height {
		return maxEdge, max(1, (height*maxEdge+width/2)/width)
	}
	return max(1, (width*maxEdge+height/2)/height), maxEdge
}

// finishPreview turns a decoded Photo into the cached JPEG: downscale first so
// any rotation works on the small image, then orient, then encode once. When
// nothing needs to change, the original JPEG bytes are returned untouched.
func finishPreview(original []byte, decoded image.Image, orientation int, maxEdge int) ([]byte, error) {
	b := decoded.Bounds()
	upright := orientation <= orientationNormal || orientation > 8
	if original != nil && upright && fits(b.Dx(), b.Dy(), maxEdge) {
		return original, nil
	}
	return encodeJPEG(applyOrientation(Downscale(decoded, maxEdge), orientation))
}

// limitJPEG downscales an already encoded JPEG, such as a developed RAW,
// only when it exceeds maxEdge; the header alone decides, so a JPEG that fits
// is neither decoded nor re-encoded.
func limitJPEG(data []byte, maxEdge int) ([]byte, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read preview JPEG size: %w", err)
	}
	if fits(config.Width, config.Height, maxEdge) {
		return data, nil
	}
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode preview JPEG: %w", err)
	}
	return encodeJPEG(Downscale(decoded, maxEdge))
}
