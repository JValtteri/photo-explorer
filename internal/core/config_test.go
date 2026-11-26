package core_test

import (
	"reflect"
	"testing"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestNormalizePreferencesKeepsExplicitEmptyFieldsAndRejectsInvalidSort(t *testing.T) {
	defaults := core.DefaultPreferences("/home")
	stored := core.Preferences{
		RegularFolder: core.DetailProfile{Fields: []core.MetadataField{}},
		Sort:          core.SortState{Field: core.ISOField, Direction: core.SortDirection(99)},
	}

	got := core.NormalizePreferences(stored, defaults)
	if got.RegularFolder.Fields == nil || len(got.RegularFolder.Fields) != 0 {
		t.Errorf("hidden Regular fields: got %v, want an empty non-nil slice", got.RegularFolder.Fields)
	}
	if want := defaults.Sort; got.Sort != want {
		t.Errorf("invalid sort: got %+v, want %+v", got.Sort, want)
	}
	if want := defaults.PhotoFolder.Fields; !reflect.DeepEqual(got.PhotoFolder.Fields, want) {
		t.Errorf("default Photo fields: got %v, want %v", got.PhotoFolder.Fields, want)
	}
}
