package core

import (
	"context"
	"fmt"
)

// preferencesMerge copies one owner's fields into the newest stored snapshot.
// Explorer and PreviewPanel both own parts of the same Preferences value, so
// each save reloads before merging to avoid rolling back the other owner's
// most recent changes.
type preferencesMerge func(latest, current *Preferences)

// savePreferences is the single Load → merge → Save flow for shared
// preferences. A nil Configuration keeps state in memory.
func savePreferences(ctx context.Context, config Configuration, current Preferences, merge preferencesMerge) error {
	if config == nil {
		return nil
	}
	latest, err := config.Load(ctx)
	if err != nil {
		return fmt.Errorf("load preferences before save: %w", err)
	}
	merged := clonePreferences(latest)
	merge(&merged, &current)
	if err := config.Save(ctx, merged); err != nil {
		return fmt.Errorf("save preferences: %w", err)
	}
	return nil
}

// mergeExplorerPreferences carries the detail profiles, widths, sort, start
// Folder and the child Folder sizes switch into the latest snapshot while preserving preview-owned state.
func mergeExplorerPreferences(latest, current *Preferences) {
	latest.StartFolder = current.StartFolder
	latest.PhotoFolder = cloneDetailProfile(current.PhotoFolder)
	latest.RegularFolder = cloneDetailProfile(current.RegularFolder)
	latest.Sort = current.Sort
	latest.SkipChildFolderSizes = current.SkipChildFolderSizes
}

// mergePreviewPreferences carries preview-owned state into the latest snapshot
// while preserving Explorer-owned state.
func mergePreviewPreferences(latest, current *Preferences) {
	latest.PreviewOpen = cloneBoolPtr(current.PreviewOpen)
	latest.PreviewWidth = current.PreviewWidth
	latest.PreviewPhotoFields = CloneFields(current.PreviewPhotoFields)
	latest.PreviewRegularFields = CloneFields(current.PreviewRegularFields)
}
