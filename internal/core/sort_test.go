package core_test

import (
	"context"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

type fakeConfiguration struct {
	prefs   core.Preferences
	loads   int
	saves   int
	saveErr error
}

func (f *fakeConfiguration) Load(context.Context) (core.Preferences, error) {
	f.loads++
	return f.prefs, nil
}

func (f *fakeConfiguration) Save(_ context.Context, preferences core.Preferences) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.prefs = preferences
	return nil
}

func names(entries []core.Entry) []string {
	result := make([]string, 0, len(entries))
	for _, entry := range entries {
		result = append(result, entry.Name)
	}
	return result
}

func TestExplorerFieldHeaderCyclesAscendingDescendingAndDefault(t *testing.T) {
	files := fakeFileSystem{infos: []core.FileInfo{
		{Name: "z.txt", Path: "/p/z.txt", Size: 30},
		{Name: "a.txt", Path: "/p/a.txt", Size: 10},
		{Name: "Folder", Path: "/p/Folder", IsFolder: true, Size: 40},
		{Name: "m.txt", Path: "/p/m.txt", Size: 20},
	}}
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorerWithOptions(context.Background(), files, core.ExplorerOptions{Configuration: config})
	if err != nil {
		t.Fatalf("NewExplorerWithOptions: %v", err)
	}
	ctx := context.Background()

	entries, err := explorer.Open(ctx, "/p")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := names(entries), []string{"Folder", "a.txt", "m.txt", "z.txt"}; !equalStrings(got, want) {
		t.Fatalf("default order: got %v, want %v", got, want)
	}

	assertSort := func(field core.MetadataField, state core.SortState, want []string) {
		t.Helper()
		if err := explorer.ClickFieldHeader(ctx, field); err != nil {
			t.Fatalf("ClickFieldHeader(%s): %v", field, err)
		}
		if got := names(explorer.Entries()); !equalStrings(got, want) {
			t.Errorf("sort %s %+v: got %v, want %v", field, state, got, want)
		}
		if got := explorer.CurrentSort(); got != state {
			t.Errorf("current sort: got %+v, want %+v", got, state)
		}
	}

	assertSort(core.SizeField, core.SortState{Field: core.SizeField, Direction: core.SortAscending}, []string{"a.txt", "m.txt", "z.txt", "Folder"})
	assertSort(core.SizeField, core.SortState{Field: core.SizeField, Direction: core.SortDescending}, []string{"Folder", "z.txt", "m.txt", "a.txt"})
	assertSort(core.SizeField, core.SortState{Field: core.NameField, Direction: core.SortDefault}, []string{"Folder", "a.txt", "m.txt", "z.txt"})

	if config.saves != 3 {
		t.Errorf("configuration saves: got %d, want 3", config.saves)
	}
	if got := config.prefs.Sort; got != (core.SortState{Field: core.NameField, Direction: core.SortDefault}) {
		t.Errorf("persisted sort: got %+v, want the default order", got)
	}
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestExplorerSortsCanonicalNumericValues(t *testing.T) {
	files := fakeFileSystem{infos: []core.FileInfo{
		{Name: "slow.jpg", Path: "/p/slow.jpg", Size: 10},
		{Name: "fast.jpg", Path: "/p/fast.jpg", Size: 10},
		{Name: "small.jpg", Path: "/p/small.jpg", Size: 10},
		{Name: "large.jpg", Path: "/p/large.jpg", Size: 10},
	}}
	reader := metadataReaderFunc(func(_ context.Context, file core.FileInfo) (core.Metadata, error) {
		switch file.Name {
		case "slow.jpg":
			return core.Metadata{ExposureTime: 1.0 / 125, ISO: 100, Resolution: core.Resolution{Width: 4000, Height: 3000}}, nil
		case "fast.jpg":
			return core.Metadata{ExposureTime: 1.0 / 500, ISO: 400, Resolution: core.Resolution{Width: 1000, Height: 800}}, nil
		case "small.jpg":
			return core.Metadata{ExposureTime: 1.0 / 250, ISO: 200, Resolution: core.Resolution{Width: 2000, Height: 1500}}, nil
		default:
			return core.Metadata{ExposureTime: 1, ISO: 800, Resolution: core.Resolution{Width: 8000, Height: 6000}}, nil
		}
	})
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorerWithOptions(context.Background(), files, core.ExplorerOptions{
		Configuration:  config,
		MetadataReader: reader,
	})
	if err != nil {
		t.Fatalf("NewExplorerWithOptions: %v", err)
	}
	ctx := context.Background()

	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ExposureTimeField); err != nil {
		t.Fatalf("sort Exposure Time: %v", err)
	}
	if got, want := names(explorer.Entries()), []string{"fast.jpg", "small.jpg", "slow.jpg", "large.jpg"}; !equalStrings(got, want) {
		t.Errorf("Exposure Time ascending: got %v, want %v", got, want)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ResolutionField); err != nil {
		t.Fatalf("sort Resolution: %v", err)
	}
	if got, want := names(explorer.Entries()), []string{"fast.jpg", "small.jpg", "slow.jpg", "large.jpg"}; !equalStrings(got, want) {
		t.Errorf("Resolution ascending: got %v, want %v", got, want)
	}
}

func TestExplorerPlacesMissingValuesLastInBothDirections(t *testing.T) {
	files := fakeFileSystem{infos: []core.FileInfo{
		{Name: "missing.jpg", Path: "/p/missing.jpg"},
		{Name: "z.txt", Path: "/p/z.txt"},
		{Name: "low.jpg", Path: "/p/low.jpg"},
		{Name: "high.jpg", Path: "/p/high.jpg"},
		{Name: "Folder", Path: "/p/Folder", IsFolder: true},
	}}
	reader := metadataReaderFunc(func(_ context.Context, file core.FileInfo) (core.Metadata, error) {
		switch file.Name {
		case "low.jpg":
			return core.Metadata{ISO: 100}, nil
		case "high.jpg":
			return core.Metadata{ISO: 1600}, nil
		default:
			return core.Metadata{}, nil
		}
	})
	config := &fakeConfiguration{}
	explorer, err := core.NewExplorerWithOptions(context.Background(), files, core.ExplorerOptions{
		Configuration:  config,
		MetadataReader: reader,
	})
	if err != nil {
		t.Fatalf("NewExplorerWithOptions: %v", err)
	}
	ctx := context.Background()
	if _, err := explorer.Open(ctx, "/p"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ISOField); err != nil {
		t.Fatalf("sort ISO ascending: %v", err)
	}
	missingLast := []string{"low.jpg", "high.jpg", "Folder", "missing.jpg", "z.txt"}
	if got := names(explorer.Entries()); !equalStrings(got, missingLast) {
		t.Errorf("ISO ascending: got %v, want %v", got, missingLast)
	}
	if err := explorer.ClickFieldHeader(ctx, core.ISOField); err != nil {
		t.Fatalf("sort ISO descending: %v", err)
	}
	wantDescending := []string{"high.jpg", "low.jpg", "Folder", "missing.jpg", "z.txt"}
	if got := names(explorer.Entries()); !equalStrings(got, wantDescending) {
		t.Errorf("ISO descending: got %v, want %v", got, wantDescending)
	}
}

func TestExplorerRestoresPersistedSortOnRestart(t *testing.T) {
	files := fakeFileSystem{infos: []core.FileInfo{
		{Name: "low.jpg", Path: "/p/low.jpg"},
		{Name: "high.jpg", Path: "/p/high.jpg"},
		{Name: "missing.jpg", Path: "/p/missing.jpg"},
		{Name: "Folder", Path: "/p/Folder", IsFolder: true},
	}}
	reader := metadataReaderFunc(func(_ context.Context, file core.FileInfo) (core.Metadata, error) {
		if file.Name == "low.jpg" {
			return core.Metadata{ISO: 100}, nil
		}
		if file.Name == "high.jpg" {
			return core.Metadata{ISO: 1600}, nil
		}
		return core.Metadata{}, nil
	})
	config := &fakeConfiguration{prefs: core.Preferences{
		StartFolder: "/p",
		Sort:        core.SortState{Field: core.ISOField, Direction: core.SortAscending},
	}}
	explorer, err := core.NewExplorerWithOptions(context.Background(), files, core.ExplorerOptions{
		Configuration:  config,
		MetadataReader: reader,
	})
	if err != nil {
		t.Fatalf("NewExplorerWithOptions: %v", err)
	}
	entries, err := explorer.Open(context.Background(), "/p")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := names(entries), []string{"low.jpg", "high.jpg", "Folder", "missing.jpg"}; !equalStrings(got, want) {
		t.Errorf("restored ascending sort: got %v, want %v", got, want)
	}
	if err := explorer.ClickFieldHeader(context.Background(), core.ISOField); err != nil {
		t.Fatalf("reverse sort: %v", err)
	}
	if got, want := names(explorer.Entries()), []string{"high.jpg", "low.jpg", "Folder", "missing.jpg"}; !equalStrings(got, want) {
		t.Errorf("descending sort with missing last: got %v, want %v", got, want)
	}
}
