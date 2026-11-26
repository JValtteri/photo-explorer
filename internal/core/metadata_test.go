package core_test

import (
	"context"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type fakeMetadataReader struct {
	out   core.Metadata
	err   error
	calls []string
}

func (f *fakeMetadataReader) Read(_ context.Context, file core.FileInfo) (core.Metadata, error) {
	f.calls = append(f.calls, file.Name)
	return f.out, f.err
}

func TestEmptyFileStillDisplaysZeroSize(t *testing.T) {
	metadata := core.Metadata{Size: 0}
	if got := metadata.FieldText(core.SizeField); got != "0 B" {
		t.Errorf("Size display: got %q, want 0 B", got)
	}
}

func TestExplorerShowsCommonAndPhotoMetadataFields(t *testing.T) {
	created := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	modified := time.Date(2024, 6, 7, 8, 9, 10, 0, time.UTC)
	taken := time.Date(2023, 4, 5, 6, 7, 8, 0, time.UTC)
	files := &testFS{flat: []core.FileInfo{
		{
			Name: "holiday.jpg", Path: "/photos/holiday.jpg", Size: 2048,
			Created: created, Modified: modified, Owner: "valtteri", Permissions: "-rw-r--r--",
		},
		{Name: "notes.txt", Path: "/photos/notes.txt", Size: 12, Modified: modified},
		{Name: "album", Path: "/photos/album", IsFolder: true},
	}}
	reader := &fakeMetadataReader{out: core.Metadata{
		DateTaken:    taken,
		Camera:       "Canon EOS R6",
		Lens:         "RF 50mm F1.2 L USM",
		FocalLength:  50,
		ExposureTime: 1.0 / 125,
		ISO:          200,
		Aperture:     2.8,
		Resolution:   core.Resolution{Width: 4000, Height: 3000},
	}}

	entries, err := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(2)).ListFolder(context.Background(), "/photos")
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	byName := make(map[string]core.Entry, len(entries))
	for _, entry := range entries {
		byName[entry.Name] = entry
	}

	photo := byName["holiday.jpg"]
	if photo.Metadata.Name != "holiday.jpg" || photo.Metadata.Type != "JPEG Photo" || photo.Metadata.Size != 2048 {
		t.Errorf("common fields: got %+v", photo.Metadata)
	}
	if !photo.Metadata.Created.Equal(created) || !photo.Metadata.Modified.Equal(modified) {
		t.Errorf("Created/Modified: got %v/%v, want %v/%v", photo.Metadata.Created, photo.Metadata.Modified, created, modified)
	}
	if photo.Metadata.Owner != "valtteri" || photo.Metadata.Permissions != "-rw-r--r--" {
		t.Errorf("Owner/Permissions: got %q/%q", photo.Metadata.Owner, photo.Metadata.Permissions)
	}
	if !photo.Metadata.DateTaken.Equal(taken) || photo.Metadata.DateTaken.Equal(modified) {
		t.Errorf("Date Taken: got %v, want %v (Modified %v)", photo.Metadata.DateTaken, taken, modified)
	}
	if photo.Metadata.Camera != "Canon EOS R6" || photo.Metadata.Lens != "RF 50mm F1.2 L USM" || photo.Metadata.FocalLength != 50 {
		t.Errorf("equipment fields: got %+v", photo.Metadata)
	}
	if photo.Metadata.ExposureTime != 1.0/125 || photo.Metadata.ISO != 200 || photo.Metadata.Aperture != 2.8 {
		t.Errorf("exposure fields: got %+v", photo.Metadata)
	}
	if photo.Metadata.Resolution != (core.Resolution{Width: 4000, Height: 3000}) {
		t.Errorf("Resolution: got %+v", photo.Metadata.Resolution)
	}
	if got := photo.Metadata.FieldText(core.ExposureTimeField); got != "1/125 s" {
		t.Errorf("Exposure Time display: got %q", got)
	}
	if got := photo.Metadata.FieldText(core.ApertureField); got != "f/2.8" {
		t.Errorf("Aperture display: got %q", got)
	}
	if got := photo.Metadata.FieldText(core.ResolutionField); got != "4000 × 3000" {
		t.Errorf("Resolution display: got %q", got)
	}

	for _, name := range []string{"notes.txt", "album"} {
		entry := byName[name]
		if entry.Metadata.HasPhotoValues() {
			t.Errorf("%s: unexpected Photo Metadata Fields: %+v", name, entry.Metadata)
		}
		if got := entry.Metadata.FieldText(core.ISOField); got != "" {
			t.Errorf("%s: ISO display got %q, want blank", name, got)
		}
	}
	if got := byName["notes.txt"].Metadata.Created; !got.IsZero() {
		t.Errorf("notes.txt Created: got %v, want blank", got)
	}
	if len(reader.calls) != 1 || reader.calls[0] != "holiday.jpg" {
		t.Errorf("reader calls: got %v, want only the Photo", reader.calls)
	}
}
