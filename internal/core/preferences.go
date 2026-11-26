package core

import (
	"context"
	"fmt"
	"reflect"
)

// Preferences returns a copy of the preferences currently in use.
func (e *Explorer) Preferences() Preferences {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return clonePreferences(e.prefs)
}

// CurrentSort returns the sort used for the detail view.
func (e *Explorer) CurrentSort() SortState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.prefs.Sort
}

// ClickFieldHeader cycles a displayed Metadata Field through ascending,
// descending and the default order, persisting each state.
func (e *Explorer) ClickFieldHeader(ctx context.Context, field MetadataField) error {
	if !validField(field) {
		return fmt.Errorf("unknown Metadata Field %q", field)
	}
	return e.changePreferences(ctx, func(prefs *Preferences) bool {
		switch {
		case prefs.Sort.Direction == SortDefault || prefs.Sort.Field != field:
			prefs.Sort = SortState{Field: field, Direction: SortAscending}
		case prefs.Sort.Direction == SortAscending:
			prefs.Sort = SortState{Field: field, Direction: SortDescending}
		default:
			prefs.Sort = SortState{Field: NameField, Direction: SortDefault}
		}
		return true
	})
}

// CurrentProfile is the detail profile selected by the current Folder's
// classification. A Folder is a Photo Folder when one of its Photos yielded
// metadata; every other Folder is a Regular Folder.
func (e *Explorer) CurrentProfile() FolderProfile {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.currentProfileLocked()
}

// Profile returns a copy of one configured detail profile.
func (e *Explorer) Profile(profile FolderProfile) DetailProfile {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if detail := detailProfile(&e.prefs, profile); detail != nil {
		return cloneDetailProfile(*detail)
	}
	return DetailProfile{}
}

// VisibleFields returns the Metadata Fields of the current profile, in the
// user's order. Profile settings alone decide which fields are displayed.
func (e *Explorer) VisibleFields() []MetadataField {
	e.mu.RLock()
	defer e.mu.RUnlock()
	detail := detailProfile(&e.prefs, e.currentProfileLocked())
	return append([]MetadataField(nil), detail.Fields...)
}

// FieldWidth returns the stored width in pixels of a Metadata Field in the
// current profile.
func (e *Explorer) FieldWidth(field MetadataField) int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	detail := detailProfile(&e.prefs, e.currentProfileLocked())
	if width := detail.Widths[field]; width >= MinFieldWidth {
		return width
	}
	return defaultWidth(field)
}

// SetProfileFields replaces a profile's field selection and order. An empty
// slice hides every field; that choice is persisted like any other selection.
func (e *Explorer) SetProfileFields(ctx context.Context, profile FolderProfile, fields []MetadataField) error {
	if !validProfile(profile) {
		return fmt.Errorf("unknown Folder profile %q", profile)
	}
	return e.changePreferences(ctx, func(prefs *Preferences) bool {
		detail := detailProfile(prefs, profile)
		next := validFields(fields)
		if reflect.DeepEqual(detail.Fields, next) {
			return false
		}
		detail.Fields = next
		return true
	})
}

// MoveProfileField moves a field within a profile by delta positions. A
// positive delta moves it toward the end of the field order.
func (e *Explorer) MoveProfileField(ctx context.Context, profile FolderProfile, field MetadataField, delta int) error {
	if !validProfile(profile) {
		return fmt.Errorf("unknown Folder profile %q", profile)
	}
	return e.changePreferences(ctx, func(prefs *Preferences) bool {
		fields := detailProfile(prefs, profile).Fields
		from := fieldIndex(fields, field)
		if from < 0 {
			return false
		}
		to := from + delta
		if to < 0 || to >= len(fields) || to == from {
			return false
		}
		fields[from], fields[to] = fields[to], fields[from]
		return true
	})
}

// SetFieldWidth stores a column width in pixels for one Metadata Field.
func (e *Explorer) SetFieldWidth(ctx context.Context, profile FolderProfile, field MetadataField, width int) error {
	if !validProfile(profile) {
		return fmt.Errorf("unknown Folder profile %q", profile)
	}
	if !validField(field) {
		return fmt.Errorf("unknown Metadata Field %q", field)
	}
	return e.changePreferences(ctx, func(prefs *Preferences) bool {
		detail := detailProfile(prefs, profile)
		if width < MinFieldWidth {
			width = MinFieldWidth
		}
		if detail.Widths[field] == width {
			return false
		}
		if detail.Widths == nil {
			detail.Widths = make(map[MetadataField]int)
		}
		detail.Widths[field] = width
		return true
	})
}

func (e *Explorer) currentProfileLocked() FolderProfile {
	if e.folderIsPhoto {
		return PhotoFolderProfile
	}
	return RegularFolderProfile
}

func detailProfile(prefs *Preferences, profile FolderProfile) *DetailProfile {
	switch profile {
	case PhotoFolderProfile:
		return &prefs.PhotoFolder
	case RegularFolderProfile:
		return &prefs.RegularFolder
	}
	return nil
}

func validProfile(profile FolderProfile) bool {
	return profile == PhotoFolderProfile || profile == RegularFolderProfile
}

func fieldIndex(fields []MetadataField, field MetadataField) int {
	for index, candidate := range fields {
		if candidate == field {
			return index
		}
	}
	return -1
}

// changePreferences persists a preference mutation before committing it to
// the in-memory state, so a failed save leaves the visible view unchanged.
func (e *Explorer) changePreferences(ctx context.Context, mutate func(*Preferences) bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := clonePreferences(e.prefs)
	if !mutate(&next) {
		return nil
	}
	if e.config != nil {
		latest, err := e.config.Load(ctx)
		if err != nil {
			return fmt.Errorf("load preferences before save: %w", err)
		}
		next = explorerPreferencesForSave(next, latest)
		if err := e.config.Save(ctx, next); err != nil {
			return fmt.Errorf("save preferences: %w", err)
		}
	}
	e.prefs = next
	e.entries = SortEntries(e.entries, e.prefs.Sort)
	return nil
}
