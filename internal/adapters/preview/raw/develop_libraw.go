//go:build cgo && !ci

package raw

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"

	"github.com/jvaltteri/photo-explorer/internal/adapters/libraw"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

const jpegQuality = 85

// develop decodes and renders one RAW file through LibRaw, then encodes the
// bitmap as a JPEG so core and the UI never handle decoded images.
func (d *Developer) develop(ctx context.Context, file core.FileInfo, options Options) (core.PreviewImage, error) {
	if err := ctx.Err(); err != nil {
		return core.PreviewImage{}, err
	}
	processor, err := libraw.NewProcessor()
	if err != nil {
		return core.PreviewImage{}, fmt.Errorf("open LibRaw processor: %w", err)
	}
	defer processor.Close()

	// The binding writes only these fields into the handle's own parameters;
	// LibRaw's other defaults (valid crop and grey boxes among them) stay.
	if err := processor.SetOutputParams(libraw.OutputParams{
		UseCameraWB:     options.UseCameraWB,
		UseCameraMatrix: options.UseCameraMatrix,
		OutputColor:     int(options.OutputColor),
		OutputBPS:       8,
		HalfSize:        options.HalfSize,
		UserFlip:        options.UserFlip,
	}); err != nil {
		return core.PreviewImage{}, fmt.Errorf("set LibRaw output params: %w", err)
	}

	data, err := readRawBytes(ctx, d.files, file)
	if err != nil {
		return core.PreviewImage{}, err
	}
	if err := processor.OpenBuffer(data); err != nil {
		return core.PreviewImage{}, fmt.Errorf("open RAW file: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return core.PreviewImage{}, err
	}
	if err := processor.Unpack(); err != nil {
		return core.PreviewImage{}, fmt.Errorf("unpack RAW file: %w", err)
	}
	if err := processor.DcrawProcess(); err != nil {
		return core.PreviewImage{}, fmt.Errorf("process RAW file: %w", err)
	}
	rendered, err := processor.MemImage()
	if err != nil {
		return core.PreviewImage{}, fmt.Errorf("render RAW bitmap: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return core.PreviewImage{}, err
	}

	bitmap, err := toImage(rendered)
	if err != nil {
		return core.PreviewImage{}, err
	}
	scaled := preview.Downscale(bitmap, d.maxEdge)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, scaled, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return core.PreviewImage{}, fmt.Errorf("encode developed JPEG: %w", err)
	}
	return core.PreviewImage{Data: encoded.Bytes(), MIMEType: "image/jpeg"}, nil
}

func toImage(rendered libraw.Bitmap) (image.Image, error) {
	if rendered.Width == 0 || rendered.Height == 0 {
		return nil, fmt.Errorf("LibRaw returned an empty bitmap")
	}
	if rendered.Bits != 8 {
		return nil, fmt.Errorf("LibRaw returned %d bits per sample, want 8", rendered.Bits)
	}
	if rendered.Colors != 3 && rendered.Colors != 4 {
		return nil, fmt.Errorf("LibRaw returned %d colour components, want 3 or 4", rendered.Colors)
	}
	width, height := rendered.Width, rendered.Height
	stride := rendered.Colors * width
	if len(rendered.Data) < stride*height {
		return nil, fmt.Errorf("LibRaw bitmap is too short: %d bytes for %dx%d", len(rendered.Data), width, height)
	}
	bitmap := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		source := rendered.Data[y*stride : (y+1)*stride]
		for x := 0; x < width; x++ {
			pixel := source[x*rendered.Colors:]
			colour := color.RGBA{R: pixel[0], G: pixel[1], B: pixel[2], A: 255}
			if rendered.Colors == 4 {
				colour.A = pixel[3]
			}
			bitmap.SetRGBA(x, y, colour)
		}
	}
	return bitmap, nil
}
