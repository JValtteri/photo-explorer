//go:build cgo && !ci

package libraw

import (
	"bytes"
	"errors"
	"os"
	"sync"
	"testing"
)

const fixture = "../metadata/testdata/fixtures/RAW_CANON_R6.CR3"

// LibRaw error codes from libraw_const.h (cgo is not available in tests).
const (
	codeFileUnsupported = -2
	codeOutOfOrderCall  = -4
)

func newProcessor(t *testing.T) *Processor {
	t.Helper()
	processor, err := NewProcessor()
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	t.Cleanup(processor.Close)
	return processor
}

func readFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func wantLibRawError(t *testing.T, err error, op string, code int) {
	t.Helper()
	var librawErr *Error
	if !errors.As(err, &librawErr) {
		t.Fatalf("got %v (%T), want *Error", err, err)
	}
	if librawErr.Op != op || librawErr.Code != code || librawErr.Message == "" {
		t.Fatalf("got %+v, want op %q, code %d and LibRaw's message", librawErr, op, code)
	}
}

func TestOpenBufferRejectsCorruptDataWithLibRawMessage(t *testing.T) {
	processor := newProcessor(t)
	err := processor.OpenBuffer(bytes.Repeat([]byte("not a raw file "), 64))
	wantLibRawError(t, err, "open buffer", codeFileUnsupported)
	if processor.input != nil {
		t.Error("input copy kept after a failed open")
	}
}

func TestOpenBufferRejectsEmptyInput(t *testing.T) {
	processor := newProcessor(t)
	if err := processor.OpenBuffer(nil); err == nil {
		t.Fatal("OpenBuffer(nil): got nil error")
	}
	if processor.input != nil {
		t.Error("input copy allocated for empty input")
	}
}

func TestUnpackBeforeOpenIsOutOfOrder(t *testing.T) {
	processor := newProcessor(t)
	wantLibRawError(t, processor.Unpack(), "unpack", codeOutOfOrderCall)
	wantLibRawError(t, processor.DcrawProcess(), "dcraw process", codeOutOfOrderCall)
	_, err := processor.MemImage()
	wantLibRawError(t, err, "make memory image", codeOutOfOrderCall)

	// LibRaw itself would render an opened but unprocessed input.
	if err := processor.OpenBuffer(readFixture(t)); err != nil {
		t.Fatalf("OpenBuffer: %v", err)
	}
	if err := processor.Unpack(); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	_, err = processor.MemImage()
	wantLibRawError(t, err, "make memory image", codeOutOfOrderCall)
}

func TestCloseIsIdempotentAndReleasesEverything(t *testing.T) {
	processor, err := NewProcessor()
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if err := processor.OpenBuffer(readFixture(t)); err != nil {
		t.Fatalf("OpenBuffer: %v", err)
	}
	processor.Close()
	processor.Close()
	if processor.data != nil || processor.input != nil {
		t.Fatal("Close left the handle or input copy behind")
	}
	if err := processor.OpenBuffer([]byte{1}); !errors.Is(err, ErrClosed) {
		t.Errorf("OpenBuffer after Close: got %v, want ErrClosed", err)
	}
	if err := processor.Unpack(); !errors.Is(err, ErrClosed) {
		t.Errorf("Unpack after Close: got %v, want ErrClosed", err)
	}
	if err := processor.SetOutputParams(OutputParams{}); !errors.Is(err, ErrClosed) {
		t.Errorf("SetOutputParams after Close: got %v, want ErrClosed", err)
	}
	if err := processor.DcrawProcess(); !errors.Is(err, ErrClosed) {
		t.Errorf("DcrawProcess after Close: got %v, want ErrClosed", err)
	}
	if _, err := processor.MemImage(); !errors.Is(err, ErrClosed) {
		t.Errorf("MemImage after Close: got %v, want ErrClosed", err)
	}
	if _, err := processor.Metadata(); !errors.Is(err, ErrClosed) {
		t.Errorf("Metadata after Close: got %v, want ErrClosed", err)
	}
}

func TestDevelopsFixtureToHalfSizeBitmap(t *testing.T) {
	processor := newProcessor(t)
	data := readFixture(t)
	if err := processor.SetOutputParams(OutputParams{
		UseCameraWB: true, UseCameraMatrix: true, OutputColor: 1, OutputBPS: 8, HalfSize: true, UserFlip: -1,
	}); err != nil {
		t.Fatalf("SetOutputParams: %v", err)
	}
	// Opening twice proves a reopen releases the first input cleanly.
	for range 2 {
		if err := processor.OpenBuffer(data); err != nil {
			t.Fatalf("OpenBuffer: %v", err)
		}
	}
	clear(data) // LibRaw must read its own copy, not the caller's slice
	if err := processor.Unpack(); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if err := processor.DcrawProcess(); err != nil {
		t.Fatalf("DcrawProcess: %v", err)
	}
	bitmap, err := processor.MemImage()
	if err != nil {
		t.Fatalf("MemImage: %v", err)
	}
	if bitmap.Width != 1703 || bitmap.Height != 1135 || bitmap.Colors != 3 || bitmap.Bits != 8 {
		t.Fatalf("got %dx%d, %d colours, %d bits; want 1703x1135, 3 colours, 8 bits",
			bitmap.Width, bitmap.Height, bitmap.Colors, bitmap.Bits)
	}
	if len(bitmap.Data) != bitmap.Width*bitmap.Height*bitmap.Colors {
		t.Errorf("bitmap has %d bytes, want %d", len(bitmap.Data), bitmap.Width*bitmap.Height*bitmap.Colors)
	}
}

func TestMetadataReadsFixtureIdentification(t *testing.T) {
	processor := newProcessor(t)
	if err := processor.OpenBuffer(readFixture(t)); err != nil {
		t.Fatalf("OpenBuffer: %v", err)
	}
	got, err := processor.Metadata()
	if err != nil {
		t.Fatalf("Metadata: %v", err)
	}
	if got.Make != "Canon" || got.Model != "EOS R6" || got.Lens != "RF70-200mm F2.8 L IS USM" {
		t.Errorf("identification: got make %q, model %q, lens %q", got.Make, got.Model, got.Lens)
	}
	if got.ISO != 100 || got.Shutter != 0.25 || got.FocalLength != 200 || got.Timestamp.IsZero() {
		t.Errorf("exposure: got %+v", got)
	}
	if got.Width == 0 || got.Height == 0 {
		t.Errorf("size: got %dx%d", got.Width, got.Height)
	}
}

// Metadata workers and the developer each use their own Processor from
// different goroutines; libraw_r must keep those handles independent.
func TestProcessorsRunConcurrently(t *testing.T) {
	data := readFixture(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			processor, err := NewProcessor()
			if err != nil {
				errs <- err
				return
			}
			defer processor.Close()
			if err := processor.OpenBuffer(data); err != nil {
				errs <- err
				return
			}
			metadata, err := processor.Metadata()
			if err == nil && metadata.Model != "EOS R6" {
				err = errors.New("wrong model " + metadata.Model)
			}
			if err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
