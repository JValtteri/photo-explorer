package preview_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/preview"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Orientation fixtures are tag-modified copies built at test time: a small
// asymmetric 32x16 JPEG (a red block in the stored top-left corner) carrying
// an EXIF Orientation tag, a minimal TIFF-based RAW whose IFD0 records the
// Orientation, and a copy of the checked-in CR3 with its CMT1 Orientation
// patched.

const (
	storedWidth  = 32
	storedHeight = 16
)

// markedJPEG encodes a storedWidth x storedHeight image with a red 8x8 block
// in the stored top-left corner and grey elsewhere.
func markedJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, storedWidth, storedHeight))
	for y := 0; y < storedHeight; y++ {
		for x := 0; x < storedWidth; x++ {
			c := color.RGBA{128, 128, 128, 255}
			if x < 8 && y < 8 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode marked JPEG: %v", err)
	}
	return buffer.Bytes()
}

// tiffWithOrientation returns a little-endian TIFF header with a single-entry
// IFD0 holding the Orientation tag.
func tiffWithOrientation(orientation uint16) []byte {
	tiff := make([]byte, 8+2+12+4)
	copy(tiff, "II*\x00")
	binary.LittleEndian.PutUint32(tiff[4:], 8)
	binary.LittleEndian.PutUint16(tiff[8:], 1)
	entry := tiff[10:22]
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3)
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], orientation)
	return tiff
}

// withEXIFOrientation inserts an APP1 Exif segment after the SOI marker.
func withEXIFOrientation(jpegData []byte, orientation uint16) []byte {
	payload := append([]byte("Exif\x00\x00"), tiffWithOrientation(orientation)...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	segment = append(segment, payload...)
	out := append([]byte(nil), jpegData[:2]...)
	out = append(out, segment...)
	return append(out, jpegData[2:]...)
}

// tiffRAW builds a minimal TIFF-based RAW: IFD0 has Orientation and points to
// an embedded JPEG strip. The embedded JPEG carries its own, contradicting
// Orientation tag, which must be ignored.
func tiffRAW(t *testing.T, orientation uint16) []byte {
	t.Helper()
	embedded := withEXIFOrientation(markedJPEG(t), 3)
	const entries = 3
	ifdSize := 2 + entries*12 + 4
	data := make([]byte, 8+ifdSize)
	copy(data, "II*\x00")
	binary.LittleEndian.PutUint32(data[4:], 8)
	binary.LittleEndian.PutUint16(data[8:], entries)
	put := func(i int, tag, kind uint16, value uint32) {
		entry := data[10+i*12:]
		binary.LittleEndian.PutUint16(entry[0:], tag)
		binary.LittleEndian.PutUint16(entry[2:], kind)
		binary.LittleEndian.PutUint32(entry[4:], 1)
		if kind == 3 {
			binary.LittleEndian.PutUint16(entry[8:], uint16(value))
		} else {
			binary.LittleEndian.PutUint32(entry[8:], value)
		}
	}
	put(0, 0x0111, 4, uint32(len(data)))     // StripOffsets
	put(1, 0x0112, 3, uint32(orientation))   // Orientation
	put(2, 0x0117, 4, uint32(len(embedded))) // StripByteCounts
	return append(data, embedded...)
}

func writeTemp(t *testing.T, name string, data []byte) core.FileInfo {
	t.Helper()
	location := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(location, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	info, err := os.Stat(location)
	if err != nil {
		t.Fatalf("stat %s: %v", name, err)
	}
	return core.FileInfo{Name: name, Path: location, Size: info.Size(), Modified: info.ModTime()}
}

func renderEmbedded(t *testing.T, file core.FileInfo) image.Image {
	t.Helper()
	got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{File: file})
	if err != nil {
		t.Fatalf("Render %s: %v", file.Name, err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("decode preview of %s: %v", file.Name, err)
	}
	return decoded
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xC000 && g < 0x4000 && b < 0x4000
}

// redCorner reports which displayed corner holds the stored top-left block.
func redCorner(img image.Image) string {
	b := img.Bounds()
	corners := map[string]image.Point{
		"top-left":     {b.Min.X + 2, b.Min.Y + 2},
		"top-right":    {b.Max.X - 3, b.Min.Y + 2},
		"bottom-left":  {b.Min.X + 2, b.Max.Y - 3},
		"bottom-right": {b.Max.X - 3, b.Max.Y - 3},
	}
	found := ""
	for name, p := range corners {
		if isRed(img.At(p.X, p.Y)) {
			if found != "" {
				return "ambiguous"
			}
			found = name
		}
	}
	return found
}

var orientationCases = []struct {
	orientation   uint16
	width, height int
	corner        string
}{
	{1, storedWidth, storedHeight, "top-left"},
	{2, storedWidth, storedHeight, "top-right"},
	{3, storedWidth, storedHeight, "bottom-right"},
	{4, storedWidth, storedHeight, "bottom-left"},
	{5, storedHeight, storedWidth, "top-left"},
	{6, storedHeight, storedWidth, "top-right"},
	{7, storedHeight, storedWidth, "bottom-right"},
	{8, storedHeight, storedWidth, "bottom-left"},
}

func assertOriented(t *testing.T, img image.Image, width, height int, corner string) {
	t.Helper()
	if img.Bounds().Dx() != width || img.Bounds().Dy() != height {
		t.Errorf("dimensions: got %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), width, height)
	}
	if got := redCorner(img); got != corner {
		t.Errorf("stored top-left block displayed at %q, want %q", got, corner)
	}
}

func TestOrdinaryJPEGPreviewAppliesOwnEXIFOrientation(t *testing.T) {
	base := markedJPEG(t)
	for _, tc := range orientationCases {
		t.Run(string(rune('0'+tc.orientation)), func(t *testing.T) {
			file := writeTemp(t, "photo.jpg", withEXIFOrientation(base, tc.orientation))
			assertOriented(t, renderEmbedded(t, file), tc.width, tc.height, tc.corner)
		})
	}
}

func TestOrdinaryJPEGWithoutRotationKeepsOriginalBytes(t *testing.T) {
	data := withEXIFOrientation(markedJPEG(t), 1)
	file := writeTemp(t, "photo.jpg", data)
	got, err := preview.New(localfs.New()).Render(context.Background(), core.PreviewRequest{File: file})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.Equal(got.Data, data) {
		t.Error("orientation-1 JPEG was transcoded")
	}
}

func TestEmbeddedRAWPreviewUsesRAWContainerOrientation(t *testing.T) {
	for _, tc := range orientationCases {
		t.Run(string(rune('0'+tc.orientation)), func(t *testing.T) {
			file := writeTemp(t, "photo.dng", tiffRAW(t, tc.orientation))
			assertOriented(t, renderEmbedded(t, file), tc.width, tc.height, tc.corner)
		})
	}
}

// patchCR3Orientation returns a copy of the CR3 with the Orientation entry of
// its CMT1 (IFD0) box set to orientation.
func patchCR3Orientation(t *testing.T, data []byte, orientation uint16) []byte {
	t.Helper()
	out := append([]byte(nil), data...)
	index := bytes.Index(out, []byte("CMT1"))
	if index < 0 {
		t.Fatal("CR3 fixture has no CMT1 box")
	}
	tiff := out[index+4:]
	order := binary.ByteOrder(binary.BigEndian)
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(tiff[4:]))
	count := int(order.Uint16(tiff[ifd:]))
	for i := 0; i < count; i++ {
		entry := tiff[ifd+2+i*12:]
		if order.Uint16(entry) == 0x0112 {
			order.PutUint16(entry[8:], orientation)
			return out
		}
	}
	t.Fatal("CR3 fixture CMT1 has no Orientation entry")
	return nil
}

func TestEmbeddedCR3PreviewUsesCMT1Orientation(t *testing.T) {
	original, err := os.ReadFile(filepath.Join("..", "metadata", "testdata", "fixtures", "RAW_CANON_R6.CR3"))
	if err != nil {
		t.Fatalf("read CR3 fixture: %v", err)
	}
	unrotated := renderEmbedded(t, metadataFixture("RAW_CANON_R6.CR3")).Bounds()
	if unrotated.Dx() <= unrotated.Dy() {
		t.Fatalf("CR3 fixture preview is not landscape: %v", unrotated)
	}
	for _, tc := range []struct {
		orientation uint16
		swapped     bool
	}{{1, false}, {3, false}, {6, true}, {8, true}} {
		t.Run(string(rune('0'+tc.orientation)), func(t *testing.T) {
			file := writeTemp(t, "photo.CR3", patchCR3Orientation(t, original, tc.orientation))
			got := renderEmbedded(t, file).Bounds()
			want := image.Pt(unrotated.Dx(), unrotated.Dy())
			if tc.swapped {
				want = image.Pt(unrotated.Dy(), unrotated.Dx())
			}
			if got.Size() != want {
				t.Errorf("dimensions: got %v, want %v", got.Size(), want)
			}
		})
	}
}

// rotatingDeveloper stands in for LibRaw, which already applies orientation
// (UserFlip -1); the adapter must pass its output through untouched.
type rotatingDeveloper struct{ data []byte }

func (d rotatingDeveloper) Render(context.Context, core.PreviewRequest) (core.PreviewImage, error) {
	return core.PreviewImage{Data: d.data, MIMEType: "image/jpeg"}, nil
}

func TestDevelopedRAWPreviewIsNotRotatedAgain(t *testing.T) {
	developed := markedJPEG(t)
	file := writeTemp(t, "photo.dng", tiffRAW(t, 6))
	got, err := preview.New(localfs.New(), preview.WithDeveloper(rotatingDeveloper{developed})).Render(
		context.Background(), core.PreviewRequest{File: file, Mode: core.PreviewDeveloped})
	if err != nil {
		t.Fatalf("Render developed: %v", err)
	}
	if !bytes.Equal(got.Data, developed) {
		t.Error("developed preview was modified by the adapter")
	}
}

// The real camera files are large and gitignored; they confirm the triage
// locally when present.
func TestRealCR2PreviewsDisplayUpright(t *testing.T) {
	for _, tc := range []struct {
		name     string
		portrait bool
	}{{"portrait.CR2", true}, {"landscape.CR2", false}} {
		t.Run(tc.name, func(t *testing.T) {
			location := filepath.Join("..", "..", "..", "test-data", tc.name)
			info, err := os.Stat(location)
			if err != nil {
				t.Skipf("local test-data file missing: %v", err)
			}
			file := core.FileInfo{Name: tc.name, Path: location, Size: info.Size(), Modified: info.ModTime()}
			bounds := renderEmbedded(t, file).Bounds()
			if portrait := bounds.Dy() > bounds.Dx(); portrait != tc.portrait {
				t.Errorf("preview %v: portrait=%v, want %v", bounds.Size(), portrait, tc.portrait)
			}
		})
	}
}
