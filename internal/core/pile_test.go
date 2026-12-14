package core_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// selectionPreviewer is a fake Previewer that returns a distinct encoded image
// for each Photo name, so pile composition can be observed through the port.
type selectionPreviewer struct {
	images   map[string]core.PreviewImage
	requests []string
}

func (p *selectionPreviewer) Render(_ context.Context, request core.PreviewRequest) (core.PreviewImage, error) {
	p.requests = append(p.requests, request.File.Name)
	if image, ok := p.images[request.File.Name]; ok {
		return image, nil
	}
	return core.PreviewImage{Data: []byte(request.File.Name), MIMEType: "image/jpeg"}, nil
}

func pileEntry(name string, metadata core.Metadata) core.Entry {
	return core.Entry{
		Name:     name,
		Path:     "/photos/" + name,
		Kind:     core.FileKind,
		Type:     core.TypeName(core.FileInfo{Name: name}),
		Metadata: metadata,
	}
}

func TestFocusSelectionShowsPileAndAggregatesPreviewFields(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(&selectionPreviewer{}, &memoryConfiguration{})
	if err := panel.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}
	fields := []core.MetadataField{core.CameraField, core.ISOField, core.DateTakenField}
	if err := panel.SetFields(ctx, true, fields); err != nil {
		t.Fatalf("SetFields: %v", err)
	}
	entries := []core.Entry{
		pileEntry("a.jpg", core.Metadata{Camera: "Canon EOS R6", ISO: 100}),
		pileEntry("b.jpg", core.Metadata{Camera: "Canon EOS R6", ISO: 200}),
	}

	view := panel.FocusSelection(ctx, entries, true)

	if view.Pile == nil {
		t.Fatal("multi-selection did not produce a Pile preview")
	}
	want := []string{
		"Camera=Canon EOS R6",
		"ISO=multiple selected",
		"Date Taken=",
	}
	if got := previewTexts(view.Fields); !reflect.DeepEqual(got, want) {
		t.Fatalf("aggregated preview fields:\n got: %q\nwant: %q", got, want)
	}
}

func TestFocusSelectionDecodesAtMostThreePhotosAndGlyphsTheRest(t *testing.T) {
	ctx := context.Background()
	previewer := &selectionPreviewer{}
	panel := core.NewPreviewPanel(previewer, &memoryConfiguration{})
	entries := []core.Entry{
		pileEntry("first.jpg", core.Metadata{Camera: "Canon"}),
		pileEntry("second.CR3", core.Metadata{Camera: "Canon"}),
		pileEntry("third.png", core.Metadata{Camera: "Canon"}),
		pileEntry("fourth.jpg", core.Metadata{Camera: "Canon"}),
		pileEntry("fifth.gif", core.Metadata{Camera: "Canon"}),
	}

	view := panel.FocusSelection(ctx, entries, true)

	if view.Pile == nil || len(view.Pile.Tiles) != len(entries) {
		t.Fatalf("Pile tiles: got %+v for %d Entries", view.Pile, len(entries))
	}
	for i, name := range []string{"first.jpg", "second.CR3", "third.png"} {
		tile := view.Pile.Tiles[i]
		if string(tile.Image.Data) != name {
			t.Errorf("tile %d image: got %q, want %q", i, tile.Image.Data, name)
		}
		if tile.Name != name {
			t.Errorf("tile %d name: got %q, want %q", i, tile.Name, name)
		}
	}
	for i, name := range []string{"fourth.jpg", "fifth.gif"} {
		index := i + 3
		tile := view.Pile.Tiles[index]
		if len(tile.Image.Data) != 0 {
			t.Errorf("tile %d should be a glyph, got image %q", index, tile.Image.Data)
		}
		if tile.Glyph != core.PilePhotoGlyph {
			t.Errorf("tile %d glyph: got %q, want %q", index, tile.Glyph, core.PilePhotoGlyph)
		}
		if tile.Name != name {
			t.Errorf("tile %d name: got %q, want %q", index, tile.Name, name)
		}
	}
	if !reflect.DeepEqual(previewer.requests, []string{"first.jpg", "second.CR3", "third.png"}) {
		t.Fatalf("decoded Photos: got %q", previewer.requests)
	}
}

func TestFocusSelectionMixesPhotoFileAndFolderGlyphs(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(&selectionPreviewer{}, &memoryConfiguration{})
	folder := core.Entry{
		Name: "album", Path: "/photos/album", Kind: core.FolderKind, Type: "Folder",
	}
	entries := []core.Entry{
		pileEntry("photo.jpg", core.Metadata{}),
		pileEntry("notes.txt", core.Metadata{}),
		folder,
	}

	view := panel.FocusSelection(ctx, entries, true)

	if view.Pile == nil || len(view.Pile.Tiles) != 3 {
		t.Fatalf("Pile tiles: %+v", view.Pile)
	}
	wantGlyphs := []core.PileGlyph{
		core.PilePhotoGlyph, core.PileFileGlyph, core.PileFolderGlyph,
	}
	for i, want := range wantGlyphs {
		if view.Pile.Tiles[i].Glyph != want {
			t.Errorf("tile %d glyph: got %q, want %q", i, view.Pile.Tiles[i].Glyph, want)
		}
	}
	if string(view.Pile.Tiles[0].Image.Data) != "photo.jpg" {
		t.Errorf("Photo was not decoded: %+v", view.Pile.Tiles[0])
	}
}

func TestFocusSelectionAggregatesSharedEmptyAndMixedEmptyValues(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(&selectionPreviewer{}, &memoryConfiguration{})
	taken := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	entries := []core.Entry{
		pileEntry("a.jpg", core.Metadata{Lens: "", ISO: 0, DateTaken: taken}),
		pileEntry("b.jpg", core.Metadata{Lens: "", ISO: 200, DateTaken: taken}),
	}

	view := panel.FocusSelection(ctx, entries, true)

	texts := map[core.MetadataField]string{}
	for _, field := range view.Fields {
		texts[field.Name] = field.Text
	}
	if texts[core.LensField] != "" {
		t.Errorf("shared blank Lens: got %q, want blank", texts[core.LensField])
	}
	if texts[core.ISOField] != core.MultipleSelectedText {
		t.Errorf("mixed blank ISO: got %q, want %q", texts[core.ISOField], core.MultipleSelectedText)
	}
	if texts[core.DateTakenField] != "2024-03-04 05:06:07" {
		t.Errorf("shared Date Taken: got %q", texts[core.DateTakenField])
	}
}

func TestFocusSelectionWithNoPreviewerShowsGlyphsAndStatus(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(nil, &memoryConfiguration{})
	entries := []core.Entry{pileEntry("a.jpg", core.Metadata{}), pileEntry("b.jpg", core.Metadata{})}

	view := panel.FocusSelection(ctx, entries, true)

	if view.Pile == nil || len(view.Pile.Tiles) != 2 {
		t.Fatalf("Pile tiles: %+v", view.Pile)
	}
	for _, tile := range view.Pile.Tiles {
		if len(tile.Image.Data) != 0 {
			t.Errorf("tile %s has an image without a Previewer", tile.Name)
		}
		if tile.Glyph != core.PilePhotoGlyph {
			t.Errorf("tile %s glyph: got %q, want %q", tile.Name, tile.Glyph, core.PilePhotoGlyph)
		}
	}
	if view.Status == "" {
		t.Error("missing non-modal status for an unavailable Previewer")
	}
}

func TestDevelopLeavesPilePreviewUnchanged(t *testing.T) {
	ctx := context.Background()
	panel := core.NewPreviewPanel(&selectionPreviewer{}, &memoryConfiguration{})
	entries := []core.Entry{pileEntry("a.jpg", core.Metadata{}), pileEntry("b.jpg", core.Metadata{})}
	panel.FocusSelection(ctx, entries, true)

	view := panel.Develop(ctx)

	if view.Pile == nil || len(view.Pile.Tiles) != 2 {
		t.Fatalf("Pile was lost on Develop: %+v", view)
	}
	if view.Mode != core.PreviewEmbedded {
		t.Errorf("Pile Mode: got %q, want %q", view.Mode, core.PreviewEmbedded)
	}
}

func TestFocusSelectionDoesNotChangeDetailEntryValues(t *testing.T) {
	ctx := context.Background()
	files := &testFS{flat: []core.FileInfo{
		{Name: "a.jpg", Path: "/photos/a.jpg", Size: 10},
		{Name: "b.jpg", Path: "/photos/b.jpg", Size: 20},
	}}
	reader := &fakeMetadataReader{out: core.Metadata{Camera: "Canon EOS R6", ISO: 100}}
	explorer := mustExplorer(t, files, core.WithMetadataReader(reader), core.WithMetadataWorkers(1))
	entries, err := explorer.Open(ctx, "/photos")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	waitMetadata(t, explorer)
	entries = explorer.Entries()
	if len(entries) != 2 {
		t.Fatalf("listed Entries: got %d, want 2", len(entries))
	}
	selected := explorer.SetSelection([]string{"/photos/a.jpg", "/photos/b.jpg"})
	panel := core.NewPreviewPanel(&selectionPreviewer{}, &memoryConfiguration{})
	view := panel.FocusSelection(ctx, selected, true)

	if view.Pile == nil {
		t.Fatal("multi-selection did not produce a Pile preview")
	}
	for _, entry := range explorer.Entries() {
		if got := entry.Metadata.FieldText(core.CameraField); got != "Canon EOS R6" {
			t.Errorf("detail Camera of %s: got %q", entry.Name, got)
		}
		if got := entry.Metadata.FieldText(core.ISOField); got != "100" {
			t.Errorf("detail ISO of %s: got %q", entry.Name, got)
		}
	}
}
