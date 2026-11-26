package core

import (
	"context"
	"fmt"
	"time"
)

// Option is a named option for NewExplorer. A single constructor with options
// replaces the overlapping Explorer constructors: all collaborators and
// timings are chosen here, before the Explorer is used.
type Option func(*explorerSetup) error

type explorerSetup struct {
	configuration   Configuration
	metadataReader  MetadataReader
	metadataWorkers int
	clock           Clock
	grace           time.Duration
}

// WithConfiguration makes field profiles, widths, sort and the start Folder
// persistent. Saved preferences are loaded during construction.
func WithConfiguration(configuration Configuration) Option {
	return func(setup *explorerSetup) error {
		setup.configuration = configuration
		return nil
	}
}

// WithMetadataReader enables Photo Metadata Fields through a bounded pool.
func WithMetadataReader(reader MetadataReader) Option {
	return func(setup *explorerSetup) error {
		setup.metadataReader = reader
		return nil
	}
}

// WithMetadataWorkers bounds concurrent metadata reads. Values below one use
// a single worker.
func WithMetadataWorkers(workers int) Option {
	return func(setup *explorerSetup) error {
		setup.metadataWorkers = workers
		return nil
	}
}

// WithClock supplies the timer used for the Folder size grace period.
func WithClock(clock Clock) Option {
	return func(setup *explorerSetup) error {
		setup.clock = clock
		return nil
	}
}

// WithFolderSizeGrace sets how long a Folder size scan survives navigation
// away before it is cancelled. The default is five seconds.
func WithFolderSizeGrace(grace time.Duration) Option {
	return func(setup *explorerSetup) error {
		setup.grace = grace
		return nil
	}
}

// NewExplorer creates an Explorer backed by a FileSystem adapter. Common
// Metadata Fields come from the port; Photo metadata and persistence are added
// with options. The signature carries a Context so saved preferences can be
// loaded before the first listing.
func NewExplorer(ctx context.Context, files FileSystem, options ...Option) (*Explorer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	setup := explorerSetup{grace: 5 * time.Second, clock: systemClock{}}
	for _, option := range options {
		if err := option(&setup); err != nil {
			return nil, err
		}
	}
	explorer := newExplorer(files)
	explorer.grace = setup.grace
	explorer.clock = setup.clock
	if setup.metadataReader != nil {
		explorer.metadata = NewMetadataLoader(setup.metadataReader, setup.metadataWorkers)
	}
	if setup.configuration != nil {
		stored, err := setup.configuration.Load(ctx)
		if err != nil {
			return nil, fmt.Errorf("load preferences: %w", err)
		}
		explorer.config = setup.configuration
		explorer.prefs = NormalizePreferences(stored, explorer.prefs)
	}
	return explorer, nil
}
