//go:build cgo && !ci

package libraw

/*
#cgo pkg-config: libraw_r
#include <stdlib.h>
#include <libraw/libraw.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"
)

// ErrClosed reports a call on a Processor after Close.
var ErrClosed = errors.New("libraw: processor is closed")

// Error is a failed LibRaw call. Message is LibRaw's own text for Code.
type Error struct {
	Op      string
	Code    int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("libraw: %s: %s (%d)", e.Op, e.Message, e.Code)
}

func check(op string, code C.int) error {
	if code == C.LIBRAW_SUCCESS {
		return nil
	}
	return &Error{Op: op, Code: int(code), Message: C.GoString(C.libraw_strerror(code))}
}

// Processor owns one LibRaw handle and the C copy of its input. It is not
// safe for concurrent use; give each goroutine its own Processor.
type Processor struct {
	data      *C.libraw_data_t
	input     unsafe.Pointer // C copy of the OpenBuffer bytes; LibRaw keeps a pointer to it
	processed bool           // DcrawProcess succeeded on the current input
}

// NewProcessor creates a LibRaw handle with LibRaw's default parameters.
// Close must be called to release it.
func NewProcessor() (*Processor, error) {
	data := C.libraw_init(0)
	if data == nil {
		return nil, errors.New("libraw: init failed")
	}
	return &Processor{data: data}, nil
}

// Close releases the handle, its decoded buffers and the input copy. It is
// idempotent.
func (p *Processor) Close() {
	if p.data != nil {
		C.libraw_close(p.data)
		p.data = nil
	}
	p.freeInput()
}

func (p *Processor) freeInput() {
	if p.input != nil {
		C.free(p.input)
		p.input = nil
	}
}

// OpenBuffer identifies a RAW file held in memory. The bytes are copied into
// C memory owned by the Processor, so data may be reused once it returns.
func (p *Processor) OpenBuffer(data []byte) error {
	if p.data == nil {
		return ErrClosed
	}
	C.libraw_recycle(p.data) // drop any earlier input before freeing its bytes
	p.freeInput()
	p.processed = false
	if len(data) == 0 {
		return &Error{Op: "open buffer", Code: int(C.LIBRAW_IO_ERROR), Message: "empty input"}
	}
	p.input = C.CBytes(data)
	if err := check("open buffer", C.libraw_open_buffer(p.data, p.input, C.size_t(len(data)))); err != nil {
		C.libraw_recycle(p.data)
		p.freeInput()
		return err
	}
	return nil
}

// Unpack decodes the RAW pixel data of the opened input.
func (p *Processor) Unpack() error {
	if p.data == nil {
		return ErrClosed
	}
	return check("unpack", C.libraw_unpack(p.data))
}

// OutputParams are the development settings the RAW developer owns. Every
// other LibRaw output parameter keeps its default.
type OutputParams struct {
	UseCameraWB     bool
	UseCameraMatrix bool
	OutputColor     int // LIBRAW_COLORSPACE value; 0 keeps LibRaw's default
	OutputBPS       int // 8 or 16
	HalfSize        bool
	UserFlip        int // -1 uses the orientation recorded in the RAW
}

// SetOutputParams writes the given fields into the handle's own parameters,
// so LibRaw's other defaults (crop and grey boxes, gamma, ...) are untouched.
// Call it before OpenBuffer: LibRaw already applies HalfSize while it
// identifies the input, so setting it later changes the output size.
func (p *Processor) SetOutputParams(params OutputParams) error {
	if p.data == nil {
		return ErrClosed
	}
	out := &p.data.params
	out.use_camera_wb = cBool(params.UseCameraWB)
	out.use_camera_matrix = cBool(params.UseCameraMatrix)
	if params.OutputColor != 0 {
		out.output_color = C.int(params.OutputColor)
	}
	out.output_bps = C.int(params.OutputBPS)
	out.half_size = cBool(params.HalfSize)
	out.user_flip = C.int(params.UserFlip)
	return nil
}

func cBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

// DcrawProcess runs LibRaw's postprocessing (white balance, demosaic, colour
// conversion, rotation) on the unpacked data.
func (p *Processor) DcrawProcess() error {
	if p.data == nil {
		return ErrClosed
	}
	if err := check("dcraw process", C.libraw_dcraw_process(p.data)); err != nil {
		return err
	}
	p.processed = true
	return nil
}

// Bitmap is a rendered image copied out of LibRaw: rows of Width pixels with
// Colors interleaved samples of Bits bits each.
type Bitmap struct {
	Width, Height int
	Colors, Bits  int
	Data          []byte
}

// MemImage copies the processed image into Go memory. It fails unless LibRaw
// produced a bitmap (rather than, say, an embedded JPEG).
func (p *Processor) MemImage() (Bitmap, error) {
	if p.data == nil {
		return Bitmap{}, ErrClosed
	}
	// LibRaw does not check the order here and renders from unprocessed
	// buffers, so the binding does.
	if !p.processed {
		return Bitmap{}, check("make memory image", C.LIBRAW_OUT_OF_ORDER_CALL)
	}
	var code C.int
	image := C.libraw_dcraw_make_mem_image(p.data, &code)
	if image == nil {
		if code == C.LIBRAW_SUCCESS {
			code = C.LIBRAW_UNSPECIFIED_ERROR
		}
		return Bitmap{}, check("make memory image", code)
	}
	defer C.libraw_dcraw_clear_mem(image)
	if image._type != C.LIBRAW_IMAGE_BITMAP {
		return Bitmap{}, fmt.Errorf("libraw: make memory image: got image type %d, want a bitmap", int(image._type))
	}
	return Bitmap{
		Width:  int(image.width),
		Height: int(image.height),
		Colors: int(image.colors),
		Bits:   int(image.bits),
		Data:   C.GoBytes(unsafe.Pointer(&image.data[0]), C.int(image.data_size)),
	}, nil
}

// Metadata is the subset of LibRaw's identification the metadata fallback
// maps. Strings are trimmed; zero means LibRaw did not report the value.
type Metadata struct {
	Make, Model                     string
	NormalizedMake, NormalizedModel string
	Lens                            string
	FocalLength                     float64 // millimetres
	Shutter                         float64 // seconds
	Aperture                        float64 // f-number
	ISO                             float64
	Timestamp                       time.Time // zero when absent
	Width, Height                   int       // output size in pixels
}

// Metadata reads the identification of the opened input.
func (p *Processor) Metadata() (Metadata, error) {
	if p.data == nil {
		return Metadata{}, ErrClosed
	}
	id, other, sizes := &p.data.idata, &p.data.other, &p.data.sizes
	metadata := Metadata{
		Make:            cString(id.make[:]),
		Model:           cString(id.model[:]),
		NormalizedMake:  cString(id.normalized_make[:]),
		NormalizedModel: cString(id.normalized_model[:]),
		Lens:            cString(p.data.lens.Lens[:]),
		FocalLength:     float64(other.focal_len),
		Shutter:         float64(other.shutter),
		Aperture:        float64(other.aperture),
		ISO:             float64(other.iso_speed),
		Width:           int(sizes.width),
		Height:          int(sizes.height),
	}
	if other.timestamp > 0 {
		metadata.Timestamp = time.Unix(int64(other.timestamp), 0).UTC()
	}
	return metadata, nil
}

// cString converts a fixed-size, possibly unterminated C char array.
func cString(chars []C.char) string {
	n := 0
	for n < len(chars) && chars[n] != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(C.GoStringN(&chars[0], C.int(n)))
}
