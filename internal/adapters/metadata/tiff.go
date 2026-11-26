package metadata

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// TIFF/EXIF tags used by the fifteen Metadata Fields. Only the standard
// EXIF/TIFF IFDs are read; thumbnail IFDs and embedded preview JPEGs are
// deliberately left alone.
const (
	tagImageWidth      uint16 = 0x0100
	tagImageLength     uint16 = 0x0101
	tagMake            uint16 = 0x010F
	tagModel           uint16 = 0x0110
	tagDateTime        uint16 = 0x0132
	tagExifIFD         uint16 = 0x8769
	tagExposureTime    uint16 = 0x829A
	tagFNumber         uint16 = 0x829D
	tagISO             uint16 = 0x8827
	tagSensitivity     uint16 = 0x8833
	tagDateTimeOrig    uint16 = 0x9003
	tagDateTimeDigit   uint16 = 0x9004
	tagFocalLength     uint16 = 0x920A
	tagPixelXDimension uint16 = 0xA002
	tagPixelYDimension uint16 = 0xA003
	tagLensMake        uint16 = 0xA433
	tagLensModel       uint16 = 0xA434
)

type tiffData struct {
	data     []byte
	little   bool
	firstIFD uint32
}

type tiffEntry struct {
	tag    uint16
	kind   uint16
	count  uint32
	value  uint32  // out-of-line offset from the TIFF header
	inline [4]byte // value bytes stored inside the IFD entry
}

// parseEXIF extracts standard EXIF values from a JPEG APP1 segment or a
// TIFF-based file. An embedded preview image's EXIF is never visited: JPEG
// parsing stops at the first Start of Scan, and TIFF IFD1 thumbnails are
// ignored.
func parseEXIF(data []byte) (core.Metadata, error) {
	var tiff []byte
	switch {
	case len(data) >= 4 && (binary.LittleEndian.Uint16(data[:2]) == 0x4949 || binary.BigEndian.Uint16(data[:2]) == 0x4D4D):
		tiff = data
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xD8:
		var err error
		tiff, err = jpegEXIF(data)
		if err != nil {
			return core.Metadata{}, err
		}
	default:
		return core.Metadata{}, fmt.Errorf("not a JPEG or TIFF-based Photo")
	}
	return readTIFF(tiff)
}

func jpegEXIF(data []byte) ([]byte, error) {
	for i := 2; i+1 < len(data); {
		if data[i] != 0xFF {
			i++
			continue
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			break
		}
		marker := data[i]
		i++
		// Standalone markers, including Start of Scan, carry no length. SOS
		// begins the compressed image; anything after it can be a preview.
		if marker == 0x01 || marker == 0xD8 || marker == 0xD9 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if marker == 0xDA {
			break
		}
		if i+2 > len(data) {
			break
		}
		length := int(binary.BigEndian.Uint16(data[i : i+2]))
		if length < 2 || i+length > len(data) {
			break
		}
		segment := data[i+2 : i+length]
		if marker == 0xE1 && len(segment) >= 6 && string(segment[:6]) == "Exif\x00\x00" {
			return segment[6:], nil
		}
		i += length
	}
	return nil, fmt.Errorf("no standard EXIF segment before the image data")
}

func readTIFF(data []byte) (core.Metadata, error) {
	t, err := newTIFF(data)
	if err != nil {
		return core.Metadata{}, err
	}
	ifd0, err := t.ifd(t.firstIFD)
	if err != nil {
		return core.Metadata{}, err
	}
	exif := map[uint16]tiffEntry{}
	if entry, ok := ifd0[tagExifIFD]; ok {
		offset, err := t.number(entry, 0)
		if err == nil {
			ifd, err := t.ifd(uint32(offset))
			if err == nil {
				exif = ifd
			}
		}
	}

	var metadata core.Metadata
	metadata.Camera = cameraName(t.text(ifd0[tagMake]), t.text(ifd0[tagModel]))
	metadata.Lens = t.text(exif[tagLensModel])
	if metadata.Lens == "" {
		metadata.Lens = t.text(exif[tagLensMake])
	}
	metadata.FocalLength = t.numberOrZero(exif[tagFocalLength])
	metadata.ExposureTime = t.numberOrZero(exif[tagExposureTime])
	metadata.ISO = t.intOrZero(exif[tagISO])
	if metadata.ISO == 0 {
		metadata.ISO = t.intOrZero(exif[tagSensitivity])
	}
	metadata.Aperture = t.numberOrZero(exif[tagFNumber])
	metadata.DateTaken = parseExifTime(t.text(exif[tagDateTimeOrig]))
	if metadata.DateTaken.IsZero() {
		metadata.DateTaken = parseExifTime(t.text(exif[tagDateTimeDigit]))
	}
	width := t.intOrZero(exif[tagPixelXDimension])
	height := t.intOrZero(exif[tagPixelYDimension])
	if width == 0 {
		width = t.intOrZero(ifd0[tagImageWidth])
	}
	if height == 0 {
		height = t.intOrZero(ifd0[tagImageLength])
	}
	metadata.Resolution = core.Resolution{Width: width, Height: height}
	return metadata, nil
}

func parseExifTime(value string) time.Time {
	when, err := time.ParseInLocation("2006:01:02 15:04:05", strings.TrimSpace(value), time.UTC)
	if err != nil {
		return time.Time{}
	}
	return when
}

func cameraName(makeName, model string) string {
	makeName, model = strings.TrimSpace(makeName), strings.TrimSpace(model)
	if model == "" {
		return makeName
	}
	if makeName == "" || strings.HasPrefix(strings.ToLower(model), strings.ToLower(makeName)) {
		return model
	}
	return makeName + " " + model
}

func newTIFF(data []byte) (*tiffData, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("truncated TIFF header")
	}
	var little bool
	switch string(data[:2]) {
	case "II":
		little = true
	case "MM":
		little = false
	default:
		return nil, fmt.Errorf("invalid TIFF byte order")
	}
	var order binary.ByteOrder = binary.BigEndian
	if little {
		order = binary.LittleEndian
	}
	if magic := order.Uint16(data[2:4]); magic != 42 {
		return nil, fmt.Errorf("invalid TIFF magic %d", magic)
	}
	return &tiffData{data: data, little: little, firstIFD: order.Uint32(data[4:8])}, nil
}

func (t *tiffData) order() binary.ByteOrder {
	if t.little {
		return binary.LittleEndian
	}
	return binary.BigEndian
}

func (t *tiffData) ifd(offset uint32) (map[uint16]tiffEntry, error) {
	entries := map[uint16]tiffEntry{}
	if uint64(offset)+2 > uint64(len(t.data)) {
		return entries, fmt.Errorf("IFD offset outside file")
	}
	count := int(t.order().Uint16(t.data[offset : offset+2]))
	if uint64(offset)+2+uint64(count)*12+4 > uint64(len(t.data)) {
		return entries, fmt.Errorf("truncated IFD")
	}
	for i := 0; i < count; i++ {
		at := int(offset) + 2 + i*12
		entry := tiffEntry{
			tag:   t.order().Uint16(t.data[at : at+2]),
			kind:  t.order().Uint16(t.data[at+2 : at+4]),
			count: t.order().Uint32(t.data[at+4 : at+8]),
			value: t.order().Uint32(t.data[at+8 : at+12]),
		}
		copy(entry.inline[:], t.data[at+8:at+12])
		entries[entry.tag] = entry
	}
	return entries, nil
}

func (t *tiffData) raw(entry tiffEntry) ([]byte, error) {
	if entry.tag == 0 {
		return nil, fmt.Errorf("tag is absent")
	}
	size := int(entry.count) * tiffTypeSize(entry.kind)
	if size <= 0 || size > len(t.data) {
		return nil, fmt.Errorf("invalid tag size")
	}
	if size <= 4 {
		return entry.inline[:size], nil
	}
	if uint64(entry.value)+uint64(size) > uint64(len(t.data)) {
		return nil, fmt.Errorf("tag value outside file")
	}
	return t.data[entry.value : entry.value+uint32(size)], nil
}

func tiffTypeSize(kind uint16) int {
	switch kind {
	case 1, 2, 6, 7: // BYTE, ASCII, SBYTE, UNDEFINED
		return 1
	case 3, 8: // SHORT, SSHORT
		return 2
	case 4, 9, 11: // LONG, SLONG, FLOAT
		return 4
	case 5, 10, 12: // RATIONAL, SRATIONAL, DOUBLE
		return 8
	}
	return 0
}

func (t *tiffData) number(entry tiffEntry, index int) (float64, error) {
	raw, err := t.raw(entry)
	if err != nil {
		return 0, err
	}
	width := tiffTypeSize(entry.kind)
	if index < 0 || (index+1)*width > len(raw) {
		return 0, fmt.Errorf("tag value index outside entry")
	}
	value := raw[index*width : (index+1)*width]
	order := t.order()
	switch entry.kind {
	case 1, 6:
		return float64(value[0]), nil
	case 3, 8:
		if entry.kind == 8 {
			return float64(int16(order.Uint16(value))), nil
		}
		return float64(order.Uint16(value)), nil
	case 4, 9:
		if entry.kind == 9 {
			return float64(int32(order.Uint32(value))), nil
		}
		return float64(order.Uint32(value)), nil
	case 5:
		denominator := order.Uint32(value[4:8])
		if denominator == 0 {
			return 0, fmt.Errorf("zero denominator")
		}
		return float64(order.Uint32(value[:4])) / float64(denominator), nil
	case 10:
		denominator := int32(order.Uint32(value[4:8]))
		if denominator == 0 {
			return 0, fmt.Errorf("zero denominator")
		}
		return float64(int32(order.Uint32(value[:4]))) / float64(denominator), nil
	}
	return 0, fmt.Errorf("unsupported TIFF value type %d", entry.kind)
}

func (t *tiffData) numberOrZero(entry tiffEntry) float64 {
	value, err := t.number(entry, 0)
	if err != nil {
		return 0
	}
	return value
}

func (t *tiffData) intOrZero(entry tiffEntry) int {
	return int(t.numberOrZero(entry))
}

func (t *tiffData) text(entry tiffEntry) string {
	raw, err := t.raw(entry)
	if err != nil || entry.kind != 2 {
		return ""
	}
	return strings.TrimRight(string(raw), "\x00 ")
}
