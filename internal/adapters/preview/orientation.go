package preview

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
)

// EXIF Orientation values (TIFF tag 0x0112). 1 is upright; 2–8 describe how
// the stored pixels must be mirrored and/or rotated for display.
const (
	tagOrientation    uint16 = 0x0112
	orientationNormal        = 1
)

// jpegOrientation reads the EXIF Orientation of an ordinary JPEG from its own
// APP1 segment. Parsing stops at the first Start of Scan, so EXIF inside any
// later embedded image is never used.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return orientationNormal
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return orientationNormal
		}
		marker := data[i+1]
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 {
			return orientationNormal
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		length := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		end := i + 2 + length
		if length < 2 || end > len(data) {
			return orientationNormal
		}
		segment := data[i+4 : end]
		if marker == 0xE1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
		i = end
	}
	return orientationNormal
}

// rawOrientation reads the Orientation recorded in a RAW Photo's main
// metadata. The embedded preview JPEG's own EXIF is deliberately ignored:
// cameras rarely keep it in step with the RAW.
func rawOrientation(data []byte) int {
	switch {
	case isTIFF(data):
		// CR2, NEF, ARW, DNG, PEF, ORF (IIRO) and RW2 (IIU) keep the main
		// Orientation in IFD0.
		return tiffOrientation(data)
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		return isobmffOrientation(data)
	case len(data) >= 92 && bytes.HasPrefix(data, []byte("FUJIFILMCCD-RAW")):
		// RAF keeps its main EXIF in the JPEG it stores at a header offset.
		offset := int(binary.BigEndian.Uint32(data[84:88]))
		length := int(binary.BigEndian.Uint32(data[88:92]))
		if offset <= 0 || length <= 0 || offset+length > len(data) {
			return orientationNormal
		}
		return jpegOrientation(data[offset : offset+length])
	}
	return orientationNormal
}

// isobmffOrientation reads IFD0 from the CMT1 box of a CR3. The box lives in
// moov; the scan stops at mdat so preview JPEGs are never consulted.
func isobmffOrientation(data []byte) int {
	limit := len(data)
	if mdat := bytes.Index(data, []byte("mdat")); mdat >= 0 {
		limit = mdat
	}
	index := bytes.Index(data[:limit], []byte("CMT1"))
	if index < 4 {
		return orientationNormal
	}
	size := int(binary.BigEndian.Uint32(data[index-4 : index]))
	end := index - 4 + size
	if size < 8 || end > len(data) {
		return orientationNormal
	}
	return tiffOrientation(data[index+4 : end])
}

func isTIFF(data []byte) bool {
	return len(data) >= 8 && (string(data[:2]) == "II" || string(data[:2]) == "MM")
}

// tiffOrientation returns the Orientation from IFD0 of a TIFF block, or 1 when
// it is absent or out of range.
func tiffOrientation(tiff []byte) int {
	if !isTIFF(tiff) {
		return orientationNormal
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return orientationNormal
	}
	count := int(order.Uint16(tiff[ifd:]))
	for i := 0; i < count; i++ {
		entry := ifd + 2 + i*12
		if entry+12 > len(tiff) {
			break
		}
		if order.Uint16(tiff[entry:]) != tagOrientation {
			continue
		}
		// SHORT (3) is standard; tolerate LONG (4) from sloppy writers.
		var value int
		switch order.Uint16(tiff[entry+2:]) {
		case 3:
			value = int(order.Uint16(tiff[entry+8:]))
		case 4:
			value = int(order.Uint32(tiff[entry+8:]))
		}
		if value >= 1 && value <= 8 {
			return value
		}
		return orientationNormal
	}
	return orientationNormal
}

// orientJPEG re-encodes a JPEG so its pixels display upright. Orientation 1
// returns the original bytes untouched.
func orientJPEG(data []byte, orientation int) ([]byte, error) {
	if orientation <= orientationNormal || orientation > 8 {
		return data, nil
	}
	decoded, _, err := decodeJPEG(data)
	if err != nil {
		return nil, err
	}
	return encodeJPEG(applyOrientation(decoded, orientation))
}

// applyOrientation mirrors and/or rotates src according to an EXIF
// Orientation value so the result displays upright.
func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation <= orientationNormal || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	source := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(source, source.Bounds(), src, b.Min, draw.Src)

	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dest := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		row := dest.Pix[y*dest.Stride:]
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch orientation {
			case 2: // mirror horizontal
				sx, sy = w-1-x, y
			case 3: // rotate 180
				sx, sy = w-1-x, h-1-y
			case 4: // mirror vertical
				sx, sy = x, h-1-y
			case 5: // transpose
				sx, sy = y, x
			case 6: // rotate 90 clockwise
				sx, sy = y, h-1-x
			case 7: // transverse
				sx, sy = w-1-y, h-1-x
			case 8: // rotate 90 counter-clockwise
				sx, sy = w-1-y, x
			}
			s := sy*source.Stride + sx*4
			copy(row[x*4:x*4+4], source.Pix[s:s+4])
		}
	}
	return dest
}
