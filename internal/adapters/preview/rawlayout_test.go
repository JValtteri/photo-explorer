package preview_test

import (
	"context"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// tiffEntry is one IFD entry of a synthetic TIFF RAW. value receives the
// file offsets of the blobs and IFDs once the layout is known.
type tiffEntry struct {
	tag, kind uint16
	count     uint32
	value     func(l tiffLayout) uint32
}

type tiffLayout struct{ blobs, ifds []uint32 }

type tiffIFD struct {
	entries []tiffEntry
	next    int // index of the next IFD in the chain, or -1
}

func fixed(v uint32) func(tiffLayout) uint32 { return func(tiffLayout) uint32 { return v } }
func blobAt(i int) func(tiffLayout) uint32   { return func(l tiffLayout) uint32 { return l.blobs[i] } }

// buildTIFF lays out a little-endian TIFF: header, IFDs (the first is IFD0),
// then blobs in order.
func buildTIFF(ifds []tiffIFD, blobs ...[]byte) []byte {
	var l tiffLayout
	offset := uint32(8)
	for _, ifd := range ifds {
		l.ifds = append(l.ifds, offset)
		offset += uint32(2 + 12*len(ifd.entries) + 4)
	}
	for _, blob := range blobs {
		l.blobs = append(l.blobs, offset)
		offset += uint32(len(blob))
	}
	out := make([]byte, 0, offset)
	out = append(out, "II*\x00"...)
	out = binary.LittleEndian.AppendUint32(out, l.ifds[0])
	for _, ifd := range ifds {
		out = binary.LittleEndian.AppendUint16(out, uint16(len(ifd.entries)))
		for _, e := range ifd.entries {
			out = binary.LittleEndian.AppendUint16(out, e.tag)
			out = binary.LittleEndian.AppendUint16(out, e.kind)
			out = binary.LittleEndian.AppendUint32(out, e.count)
			out = binary.LittleEndian.AppendUint32(out, e.value(l))
		}
		next := uint32(0)
		if ifd.next >= 0 {
			next = l.ifds[ifd.next]
		}
		out = binary.LittleEndian.AppendUint32(out, next)
	}
	for _, blob := range blobs {
		out = append(out, blob...)
	}
	return out
}

func long(tag uint16, value func(tiffLayout) uint32) tiffEntry {
	return tiffEntry{tag: tag, kind: 4, count: 1, value: value}
}

// rawSensorData stands in for the bulk of a RAW Photo that must never be read.
func rawSensorData() []byte { return make([]byte, 8<<20) }

func renderCounted(t *testing.T, name string, data []byte, maxEdge int) (*countingFS, image.Point) {
	t.Helper()
	info := core.FileInfo{Name: name, Path: name, Size: int64(len(data)), Modified: time.Unix(1, 0).UTC()}
	files := &countingFS{data: map[string][]byte{name: data}, infos: map[string]core.FileInfo{name: info}}
	_, got := renderWith(t, preview.New(files, preview.WithMaxEdge(maxEdge)), info, core.PreviewEmbedded)
	return files, got
}

func TestTIFFRAWPreviewIsLocatedFromIFDsWithoutReadingSensorData(t *testing.T) {
	thumbnail := encodeTestJPEG(t, gradient(40, 30))
	large := encodeTestJPEG(t, gradient(400, 300))
	sensor := rawSensorData()
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"strip.cr2", buildTIFF([]tiffIFD{
			// IFD0: a JPEG-compressed strip (CR2 style); IFD1: the thumbnail.
			{entries: []tiffEntry{
				long(0x0111, blobAt(1)), long(0x0117, fixed(uint32(len(large)))),
				{tag: 0x0103, kind: 3, count: 1, value: fixed(6)},
			}, next: 1},
			{entries: []tiffEntry{long(0x0201, blobAt(0)), long(0x0202, fixed(uint32(len(thumbnail))))}, next: 2},
			// IFD2: raw sensor data in a single strip.
			{entries: []tiffEntry{long(0x0111, blobAt(2)), long(0x0117, fixed(uint32(len(sensor))))}, next: -1},
		}, thumbnail, large, sensor)},
		{"subifd.nef", buildTIFF([]tiffIFD{
			{entries: []tiffEntry{
				long(0x0201, blobAt(0)), long(0x0202, fixed(uint32(len(thumbnail)))),
				{tag: 0x014a, kind: 4, count: 2, value: blobAt(3)},
			}, next: -1},
			{entries: []tiffEntry{long(0x0201, blobAt(1)), long(0x0202, fixed(uint32(len(large))))}, next: -1},
			{entries: []tiffEntry{long(0x0111, blobAt(2)), long(0x0117, fixed(uint32(len(sensor))))}, next: -1},
		}, thumbnail, large, sensor, nil)},
		{"jpgfromraw.rw2", buildTIFF([]tiffIFD{
			{entries: []tiffEntry{
				long(0x0111, blobAt(2)), long(0x0117, fixed(uint32(len(sensor)))),
				{tag: 0x002e, kind: 7, count: uint32(len(large)), value: blobAt(1)},
				long(0x0201, blobAt(0)), long(0x0202, fixed(uint32(len(thumbnail)))),
			}, next: -1},
		}, thumbnail, large, sensor)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := tc.data
			if tc.name == "subifd.nef" {
				data = patchSubIFDList(data)
			}
			files, got := renderCounted(t, tc.name, data, 0)
			if got != image.Pt(400, 300) {
				t.Errorf("preview size: got %v, want the 400x300 JPEG", got)
			}
			if limit := int64(len(large) + 64<<10); files.read > limit {
				t.Errorf("read %d bytes of a %d-byte RAW, want at most %d", files.read, len(data), limit)
			}
		})
	}
}

// patchSubIFDList writes the SubIFDs offset list (IFD1 and IFD2) into the
// trailing 8-byte blob of the subifd.nef layout.
func patchSubIFDList(data []byte) []byte {
	out := append([]byte(nil), data...)
	ifd1 := uint32(8 + 2 + 12*3 + 4)
	ifd2 := ifd1 + 2 + 12*2 + 4
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(out, ifd1), ifd2)
}

func TestRAFPreviewUsesHeaderOffsetAndItsOrientation(t *testing.T) {
	embedded := withEXIFOrientation(markedJPEG(t), 6)
	header := make([]byte, 160)
	copy(header, "FUJIFILMCCD-RAW 0201FF383501")
	binary.BigEndian.PutUint32(header[84:], uint32(len(header)))
	binary.BigEndian.PutUint32(header[88:], uint32(len(embedded)))
	data := append(append(header, embedded...), rawSensorData()...)
	files, got := renderCounted(t, "photo.RAF", data, 0)
	if got != image.Pt(storedHeight, storedWidth) {
		t.Errorf("preview size: got %v, want rotated %dx%d", got, storedHeight, storedWidth)
	}
	if limit := int64(len(embedded) + 64<<10); files.read > limit {
		t.Errorf("read %d bytes, want at most %d", files.read, limit)
	}
}

func TestUnknownRAWLayoutFallsBackToBoundedMarkerScan(t *testing.T) {
	embedded := encodeTestJPEG(t, gradient(64, 48))
	data := append(append(make([]byte, 1000), embedded...), rawSensorData()...)
	copy(data, "UNKNOWN-RAW")
	if _, got := renderCounted(t, "photo.orf", data, 0); got != image.Pt(64, 48) {
		t.Errorf("fallback preview size: got %v, want 64x48", got)
	}

	// No JPEG anywhere: the scan gives up after its byte bound.
	blank := make([]byte, 24<<20)
	info := core.FileInfo{Name: "blank.orf", Path: "blank.orf", Size: int64(len(blank)), Modified: time.Unix(1, 0).UTC()}
	files := &countingFS{data: map[string][]byte{"blank.orf": blank}, infos: map[string]core.FileInfo{"blank.orf": info}}
	if _, err := preview.New(files).Render(context.Background(), core.PreviewRequest{File: info}); err == nil {
		t.Fatal("Render succeeded for a RAW Photo without a JPEG")
	}
	if files.read > 16<<20+4096 {
		t.Errorf("fallback scan read %d bytes, want at most 16 MiB", files.read)
	}
}

func TestCorruptOrUnsupportedRAWPhotosGivePlaceholder(t *testing.T) {
	cr3, err := os.ReadFile(filepath.Join("..", "metadata", "testdata", "fixtures", "RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("read CR3 fixture: %v", err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"text.cr2", []byte("not a RAW Photo")},
		{"empty.nef", nil},
		{"dangling.dng", buildTIFF([]tiffIFD{{entries: []tiffEntry{
			long(0x0201, fixed(1<<30)), long(0x0202, fixed(1<<20)),
			{tag: 0x014a, kind: 4, count: 3, value: fixed(1 << 31)},
		}, next: 0}})},
		{"truncated.CR3", cr3[:18000]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := core.FileInfo{Name: tc.name, Path: tc.name, Size: int64(len(tc.data)), Modified: time.Unix(1, 0).UTC()}
			files := &countingFS{data: map[string][]byte{tc.name: tc.data}, infos: map[string]core.FileInfo{tc.name: info}}
			got, err := preview.New(files).Render(context.Background(), core.PreviewRequest{File: info})
			if err == nil {
				t.Fatalf("Render succeeded: %d bytes", len(got.Data))
			}
			if got.Data != nil {
				t.Errorf("failed preview returned %d bytes", len(got.Data))
			}
		})
	}
}

// The structural walk must choose the same full-size JPEG the old marker scan
// did: CR3 track 1 rather than PRVW or THMB, CR2 IFD0 rather than IFD1.
func TestRAWPreviewChoosesFullSizeEmbeddedJPEG(t *testing.T) {
	_, got := renderWith(t, preview.New(localfs.New(), preview.WithMaxEdge(0)), metadataFixture("RAW_CANON_R6.CR3"), core.PreviewEmbedded)
	if got != image.Pt(3408, 2272) {
		t.Errorf("CR3 preview size: got %v, want 3408x2272", got)
	}
	location := filepath.Join("..", "..", "..", "test-data", "landscape.CR2")
	info, err := os.Stat(location)
	if err != nil {
		t.Skipf("local test-data file missing: %v", err)
	}
	file := core.FileInfo{Name: "landscape.CR2", Path: location, Size: info.Size(), Modified: info.ModTime()}
	if _, got := renderWith(t, preview.New(localfs.New(), preview.WithMaxEdge(0)), file, core.PreviewEmbedded); got != image.Pt(5472, 3648) {
		t.Errorf("CR2 preview size: got %v, want 5472x3648", got)
	}
}

func TestRealCR2PreviewReadsOnlyHeaderAndPreview(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test-data", "portrait.CR2"))
	if err != nil {
		t.Skipf("local test-data file missing: %v", err)
	}
	start := time.Now()
	files, got := renderCounted(t, "portrait.CR2", data, preview.DefaultMaxEdge)
	t.Logf("rendered %v in %v, read %d of %d bytes", got, time.Since(start), files.read, len(data))
	if files.read > int64(len(data))/4 {
		t.Errorf("read %d of %d bytes, want only the header and the embedded JPEG", files.read, len(data))
	}
}
