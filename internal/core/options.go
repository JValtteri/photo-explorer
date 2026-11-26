package core

import (
	"context"
	"fmt"
)

// ExplorerOptions holds optional collaborators for an Explorer. A
// Configuration makes field profiles, widths and the current sort persistent;
// a MetadataReader enables Photo Metadata Fields.
type ExplorerOptions struct {
	Configuration   Configuration
	MetadataReader  MetadataReader
	MetadataWorkers int
}

// NewExplorerWithOptions creates an Explorer with optional configuration and
// Photo metadata adapters. Saved preferences are loaded immediately so the
// first listing already uses the user's field profile and sort.
func NewExplorerWithOptions(ctx context.Context, files FileSystem, options ExplorerOptions) (*Explorer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	explorer := &Explorer{files: files, prefs: DefaultPreferences("")}
	if options.MetadataReader != nil {
		explorer.metadata = NewMetadataLoader(options.MetadataReader, options.MetadataWorkers)
	}
	if options.Configuration == nil {
		return explorer, nil
	}
	stored, err := options.Configuration.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load preferences: %w", err)
	}
	explorer.config = options.Configuration
	explorer.prefs = NormalizePreferences(stored, explorer.prefs)
	return explorer, nil
}
