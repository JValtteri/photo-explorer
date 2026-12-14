package gtkui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestTypeaheadMatch(t *testing.T) {
	names := []string{"apple.jpg", "Cat.CR2", "cow.txt", "dog", "Cowboy"}
	cases := []struct {
		prefix string
		from   int
		want   int
	}{
		{"c", -1, 1},    // first match, case-insensitive
		{"c", 1, 2},     // a single letter steps on from the current row
		{"cc", 2, 4},    // a repeated letter keeps stepping
		{"c", 4, 1},     // and wraps around
		{"co", 2, 2},    // a longer prefix stays while it still matches
		{"cow", 1, 2},   // or moves to the next match
		{"cowb", 2, 4},  //
		{"x", 0, -1},    // no match
		{"DOG", -1, 3},  // case-insensitive both ways
		{"apple", 3, 0}, // wraps from below
		{"", 0, -1},     // nothing typed
	}
	for _, c := range cases {
		if got := typeaheadMatch(names, c.prefix, c.from); got != c.want {
			t.Errorf("typeaheadMatch(%q, from %d) = %d, want %d", c.prefix, c.from, got, c.want)
		}
	}
	if got := typeaheadMatch(nil, "a", -1); got != -1 {
		t.Errorf("empty list: %d", got)
	}
}

func TestPreviewFieldsFollowProfileOrder(t *testing.T) {
	e := core.Entry{Name: "a.txt", Metadata: core.Metadata{Name: "a.txt", Size: 2048}}
	got := previewFields(e, []core.MetadataField{core.SizeField, core.NameField, core.CameraField})
	if len(got) != 3 || got[0].Name != core.SizeField || got[1].Text != "a.txt" || got[2].Text != "" {
		t.Errorf("previewFields = %+v", got)
	}
	if got[0].Text != e.Metadata.FieldText(core.SizeField) {
		t.Errorf("size text %q", got[0].Text)
	}
}

func TestWindowStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo-explorer", "gtk4-window.json")
	if s, err := loadWindowState(path); err != nil || s != defaultWindowState() {
		t.Fatalf("missing file: %+v, %v", s, err)
	}
	want := windowState{Width: 1234, Height: 777, Maximized: true, TreeHidden: true, TreeWidth: 300}
	if err := saveWindowState(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadWindowState(path); err != nil || got != want {
		t.Errorf("round trip: %+v, %v; want %+v", got, err, want)
	}
	if err := os.WriteFile(path, []byte(`{"Width":10,"Height":10}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := loadWindowState(path); got != defaultWindowState() {
		t.Errorf("tiny size not ignored: %+v", got)
	}
	if err := os.WriteFile(path, []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := loadWindowState(path); err == nil || got != defaultWindowState() {
		t.Errorf("damaged file: %+v, %v", got, err)
	}
}
