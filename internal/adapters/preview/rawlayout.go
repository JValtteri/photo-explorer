package preview

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"sort"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// A RAW Photo's embedded preview is found from the container's own structure:
// TIFF IFDs (CR2, NEF, ARW, DNG, ORF, PEF, RW2), ISOBMFF boxes (CR3) or the
// RAF header. Only the headers and IFDs, a few KiB of each candidate JPEG
// header and the chosen JPEG are read; the RAW sensor data never is.
const (
	maxIFDs           = 64
	maxIFDEntries     = 1024
	maxSubIFDs        = 16
	maxBoxes          = 256
	maxMetadataBox    = 4 << 20  // moov holds CR3 metadata and track tables
	fallbackScanBytes = 16 << 20 // last-resort marker scan of unknown layouts
	maxJPEGHeadBytes  = 72 << 10 // SOI plus the largest APP1 segment
)

var (
	errOutOfRange = errors.New("range outside RAW Photo")
	// CR3 box UUIDs: the Canon metadata box in moov and the preview box.
	canonUUID   = []byte{0x85, 0xc0, 0xb6, 0x87, 0x82, 0x0f, 0x11, 0xe0, 0x81, 0x11, 0xf4, 0xce, 0x46, 0x2b, 0x6a, 0x48}
	previewUUID = []byte{0xea, 0xf4, 0x2b, 0x5e, 0x1c, 0x98, 0x4b, 0x88, 0xb9, 0xfb, 0xb7, 0xdc, 0x40, 0x6e, 0x4d, 0x16}
)

// span is a byte range of a RAW Photo that may hold a JPEG.
type span struct{ offset, length int64 }

// rawLayout is what one structural walk learns: where JPEG candidates are and
// the main Orientation. The embedded JPEG's own EXIF is deliberately not
// used: cameras rarely keep it in step with the RAW.
type rawLayout struct {
	candidates  []span
	orientation int
}

type rawFile struct {
	r    io.ReaderAt
	size int64
}

// read returns exactly n bytes at off, or an error when they are not there.
func (f rawFile) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off > f.size || n > f.size-off {
		return nil, errOutOfRange
	}
	buf := make([]byte, n)
	got, err := f.r.ReadAt(buf, off)
	if got == len(buf) {
		return buf, nil
	}
	if err == nil || err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return nil, err
}

// renderRAW produces the embedded preview of a RAW Photo with random access.
func renderRAW(ctx context.Context, files core.FileSystem, location string, maxEdge int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, err := files.OpenRandom(ctx, location)
	if err != nil {
		return nil, fmt.Errorf("open Photo %q: %w", location, err)
	}
	defer reader.Close()
	file := rawFile{r: reader, size: reader.Size()}
	layout := locateRAW(file)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	embedded, decoded, err := chooseEmbeddedJPEG(file, layout.candidates)
	if err != nil {
		// Unknown or unparsable layout: scan a bounded prefix for markers.
		data, readErr := core.ReadUpTo(reader, fallbackScanBytes)
		if readErr != nil {
			return nil, fmt.Errorf("read Photo %q: %w", location, readErr)
		}
		embedded, decoded, err = scanEmbeddedJPEG(data)
		if err != nil {
			return nil, err
		}
	}
	return finishPreview(embedded, decoded, layout.orientation, maxEdge)
}

// locateRAW walks the container structure. A walk that fails part way keeps
// what it found; an unknown layout yields no candidates.
func locateRAW(f rawFile) rawLayout {
	layout := rawLayout{orientation: orientationNormal}
	head, err := f.read(0, min(f.size, 96))
	if err != nil {
		return layout
	}
	switch {
	case isTIFF(head):
		tiffLayout(f, head, &layout)
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		isobmffLayout(f, &layout)
	case len(head) >= 92 && bytes.HasPrefix(head, []byte("FUJIFILMCCD-RAW")):
		rafLayout(f, head, &layout)
	}
	return layout
}

// tiffLayout follows IFD0, its chain and SubIFDs, collecting
// JPEGInterchangeFormat/Length pairs, single-strip images and the RW2
// JpgFromRaw tag. Each candidate is validated later by jpeg.DecodeConfig, so
// strips of raw sensor data fall away after a few header bytes.
func tiffLayout(f rawFile, head []byte, layout *rawLayout) {
	var order binary.ByteOrder = binary.BigEndian
	if head[0] == 'I' {
		order = binary.LittleEndian
	}
	queue := []int64{int64(order.Uint32(head[4:8]))}
	visited := make(map[int64]bool)
	for first := true; len(queue) > 0 && len(visited) < maxIFDs; first = false {
		offset := queue[0]
		queue = queue[1:]
		if offset < 8 || visited[offset] {
			continue
		}
		visited[offset] = true
		countBytes, err := f.read(offset, 2)
		if err != nil {
			continue
		}
		count := int64(order.Uint16(countBytes))
		if count == 0 || count > maxIFDEntries {
			continue
		}
		ifd, err := f.read(offset+2, count*12+4)
		if err != nil {
			continue
		}
		var stripOffset, stripLength, jpegOffset, jpegLength int64
		for i := int64(0); i < count; i++ {
			entry := ifd[i*12 : i*12+12]
			tag, kind, n := order.Uint16(entry), order.Uint16(entry[2:]), int64(order.Uint32(entry[4:]))
			value := tiffValue(order, kind, entry[8:])
			switch tag {
			case tagOrientation:
				if first && n == 1 && value >= 1 && value <= 8 {
					layout.orientation = int(value)
				}
			case 0x0111: // StripOffsets
				if n == 1 {
					stripOffset = value
				}
			case 0x0117: // StripByteCounts
				if n == 1 {
					stripLength = value
				}
			case 0x0201: // JPEGInterchangeFormat
				jpegOffset = value
			case 0x0202: // JPEGInterchangeFormatLength
				jpegLength = value
			case 0x002e: // JpgFromRaw (RW2): an UNDEFINED blob
				if n > 4 {
					layout.candidates = append(layout.candidates, span{int64(order.Uint32(entry[8:])), n})
				}
			case 0x014a: // SubIFDs
				queue = append(queue, subIFDs(f, order, kind, n, entry[8:])...)
			}
		}
		if stripOffset > 0 && stripLength > 0 {
			layout.candidates = append(layout.candidates, span{stripOffset, stripLength})
		}
		if jpegOffset > 0 && jpegLength > 0 {
			layout.candidates = append(layout.candidates, span{jpegOffset, jpegLength})
		}
		if next := int64(order.Uint32(ifd[count*12:])); next != 0 {
			queue = append(queue, next)
		}
	}
}

// tiffValue reads a SHORT or LONG value stored inline in an IFD entry.
func tiffValue(order binary.ByteOrder, kind uint16, field []byte) int64 {
	switch kind {
	case 3: // SHORT
		return int64(order.Uint16(field))
	case 4, 13: // LONG, IFD
		return int64(order.Uint32(field))
	}
	return 0
}

func subIFDs(f rawFile, order binary.ByteOrder, kind uint16, n int64, field []byte) []int64 {
	if (kind != 4 && kind != 13) || n < 1 {
		return nil
	}
	if n == 1 {
		return []int64{int64(order.Uint32(field))}
	}
	n = min(n, maxSubIFDs)
	list, err := f.read(int64(order.Uint32(field)), n*4)
	if err != nil {
		return nil
	}
	offsets := make([]int64, n)
	for i := range offsets {
		offsets[i] = int64(order.Uint32(list[i*4:]))
	}
	return offsets
}

// boxHeader parses an ISOBMFF box header: type, total size and header length.
// A size of 0 runs to the end of the enclosing range.
func boxHeader(b []byte, remaining int64) (string, int64, int64, bool) {
	if len(b) < 8 {
		return "", 0, 0, false
	}
	size, header := int64(binary.BigEndian.Uint32(b)), int64(8)
	switch size {
	case 0:
		size = remaining
	case 1:
		if len(b) < 16 {
			return "", 0, 0, false
		}
		size, header = int64(binary.BigEndian.Uint64(b[8:])), 16
	}
	if size < header || size > remaining {
		return "", 0, 0, false
	}
	return string(b[4:8]), size, header, true
}

// isobmffLayout walks the top-level boxes of a CR3: moov holds CMT1 (IFD0
// with Orientation), THMB and the track tables whose first track is the
// full-size JPEG; a top-level uuid box holds PRVW. mdat is never read.
func isobmffLayout(f rawFile, layout *rawLayout) {
	for offset, boxes := int64(0), 0; offset+8 <= f.size && boxes < maxBoxes; boxes++ {
		head, err := f.read(offset, min(f.size-offset, 64))
		if err != nil {
			return
		}
		kind, size, header, ok := boxHeader(head, f.size-offset)
		if !ok {
			return
		}
		switch {
		case kind == "moov" && size <= maxMetadataBox:
			if moov, err := f.read(offset+header, size-header); err == nil {
				walkBoxes(moov, offset+header, layout)
			}
		case kind == "uuid" && len(head) >= int(header)+16 && bytes.Equal(head[header:header+16], previewUUID):
			// uuid, 8 unknown bytes, then the PRVW box whose JPEG follows a
			// short header with its dimensions.
			if at := bytes.Index(head, []byte("PRVW")); at >= 0 {
				if soi := bytes.Index(head[at:], []byte{0xff, 0xd8, 0xff}); soi >= 0 {
					start := int64(at + soi)
					layout.candidates = append(layout.candidates, span{offset + start, size - start})
				}
			}
		}
		offset += size
	}
}

// walkBoxes reads the in-memory boxes of moov. base is the file offset of b.
func walkBoxes(b []byte, base int64, layout *rawLayout) {
	var sampleSize, chunkOffset int64
	for offset := int64(0); offset+8 <= int64(len(b)); {
		kind, size, header, ok := boxHeader(b[offset:], int64(len(b))-offset)
		if !ok {
			return
		}
		payload := b[offset+header : offset+size]
		switch kind {
		case "trak", "mdia", "minf", "stbl":
			walkBoxes(payload, base+offset+header, layout)
		case "uuid":
			if len(payload) >= 16 && bytes.Equal(payload[:16], canonUUID) {
				walkBoxes(payload[16:], base+offset+header+16, layout)
			}
		case "CMT1":
			layout.orientation = tiffOrientation(payload)
		case "THMB":
			if soi := bytes.Index(payload[:min(len(payload), 32)], []byte{0xff, 0xd8, 0xff}); soi >= 0 {
				layout.candidates = append(layout.candidates, span{base + offset + header + int64(soi), int64(len(payload) - soi)})
			}
		case "stsz": // version/flags, sample size, count, [sizes]
			if len(payload) >= 12 {
				sampleSize = int64(binary.BigEndian.Uint32(payload[4:]))
				if sampleSize == 0 && len(payload) >= 16 && binary.BigEndian.Uint32(payload[8:]) > 0 {
					sampleSize = int64(binary.BigEndian.Uint32(payload[12:]))
				}
			}
		case "co64": // version/flags, count, 64-bit offsets
			if len(payload) >= 16 && binary.BigEndian.Uint32(payload[4:]) > 0 {
				chunkOffset = int64(binary.BigEndian.Uint64(payload[8:]))
			}
		case "stco": // version/flags, count, 32-bit offsets
			if len(payload) >= 12 && binary.BigEndian.Uint32(payload[4:]) > 0 {
				chunkOffset = int64(binary.BigEndian.Uint32(payload[8:]))
			}
		}
		offset += size
	}
	// A sample table's first sample: CR3 track 1 is the full-size JPEG; the
	// other tracks hold raw data that DecodeConfig rejects.
	if sampleSize > 0 && chunkOffset > 0 {
		layout.candidates = append(layout.candidates, span{chunkOffset, sampleSize})
	}
}

// rafLayout reads the JPEG offset and length from a RAF header. That JPEG
// also carries the Photo's main EXIF, so its Orientation is the RAF's.
func rafLayout(f rawFile, head []byte, layout *rawLayout) {
	preview := span{int64(binary.BigEndian.Uint32(head[84:88])), int64(binary.BigEndian.Uint32(head[88:92]))}
	if preview.offset <= 0 || preview.length <= 0 {
		return
	}
	layout.candidates = append(layout.candidates, preview)
	if exif, err := f.read(preview.offset, min(preview.length, maxJPEGHeadBytes)); err == nil {
		layout.orientation = jpegOrientation(exif)
	}
}

type sizedSpan struct {
	span
	area int64
}

// chooseEmbeddedJPEG checks each candidate's dimensions with
// jpeg.DecodeConfig and fully decodes only the largest, falling back to the
// next one if that decode fails.
func chooseEmbeddedJPEG(f rawFile, candidates []span) ([]byte, image.Image, error) {
	var sized []sizedSpan
	seen := make(map[span]bool)
	for _, c := range candidates {
		if seen[c] || c.offset <= 0 || c.length <= 3 || c.length > maxPreviewBytes || c.offset > f.size || c.length > f.size-c.offset {
			continue
		}
		seen[c] = true
		config, err := jpeg.DecodeConfig(io.NewSectionReader(f.r, c.offset, c.length))
		if err != nil || config.Width <= 0 || config.Height <= 0 {
			continue
		}
		sized = append(sized, sizedSpan{c, int64(config.Width) * int64(config.Height)})
	}
	sort.SliceStable(sized, func(i, j int) bool {
		if sized[i].area != sized[j].area {
			return sized[i].area > sized[j].area
		}
		return sized[i].length > sized[j].length
	})
	for _, c := range sized {
		data, err := f.read(c.offset, c.length)
		if err != nil {
			continue
		}
		decoded, consumed, err := decodeJPEG(data)
		if err != nil || decoded.Bounds().Empty() {
			continue
		}
		return data[:consumed], decoded, nil
	}
	return nil, nil, fmt.Errorf("%w: no embedded JPEG in RAW Photo", ErrUnsupportedPreview)
}

// scanEmbeddedJPEG is the last resort for layouts the walk does not know: it
// searches a bounded prefix for JPEG SOI markers, sizes each with
// DecodeConfig and decodes only the largest.
func scanEmbeddedJPEG(data []byte) ([]byte, image.Image, error) {
	marker := []byte{0xff, 0xd8, 0xff}
	var sized []sizedSpan
	offset := 0
	for attempts := 0; attempts < maxJPEGCandidates; attempts++ {
		index := bytes.Index(data[offset:], marker)
		if index < 0 {
			break
		}
		start := offset + index
		offset = start + len(marker)
		config, err := jpeg.DecodeConfig(bytes.NewReader(data[start:]))
		if err != nil || config.Width <= 0 || config.Height <= 0 {
			continue
		}
		sized = append(sized, sizedSpan{span{int64(start), int64(len(data) - start)}, int64(config.Width) * int64(config.Height)})
	}
	sort.SliceStable(sized, func(i, j int) bool { return sized[i].area > sized[j].area })
	for _, c := range sized {
		candidate := data[c.offset:]
		decoded, consumed, err := decodeJPEG(candidate)
		if err != nil || decoded.Bounds().Empty() || consumed <= len(marker) {
			continue
		}
		return candidate[:consumed], decoded, nil
	}
	return nil, nil, fmt.Errorf("%w: no embedded JPEG in RAW Photo", ErrUnsupportedPreview)
}
