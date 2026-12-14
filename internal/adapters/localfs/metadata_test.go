package localfs_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/adapters/metadata"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestLocalFileSystemProvidesCommonFileFields(t *testing.T) {
	infos, err := localfs.New().List(context.Background(), "testdata/fixture")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, info := range infos {
		if info.Modified.IsZero() {
			t.Errorf("%s: Modified is blank", info.Name)
		}
		if info.Owner == "" {
			t.Errorf("%s: Owner is blank", info.Name)
		}
		if info.Permissions == "" {
			t.Errorf("%s: Permissions are blank", info.Name)
		}
		// Birth time is optional; when present it is never later than now
		// and is not substituted with the inode change time by core.
		if !info.Created.IsZero() && info.Created.After(time.Now()) {
			t.Errorf("%s: Created is in the future: %v", info.Name, info.Created)
		}
	}
}

func TestExplorerReadsFixtureMetadataThroughBothAdapters(t *testing.T) {
	folder := filepath.Join("..", "metadata", "testdata", "fixtures")
	files := localfs.New()
	explorer, err := core.NewExplorer(context.Background(), files,
		core.WithMetadataReader(metadata.New(files)), core.WithMetadataWorkers(4))
	if err != nil {
		t.Fatalf("NewExplorer: %v", err)
	}
	entries, err := explorer.ListFolder(context.Background(), folder)
	if err != nil {
		t.Fatalf("ListFolder: %v", err)
	}
	byName := make(map[string]core.Entry, len(entries))
	for _, entry := range entries {
		byName[entry.Name] = entry
	}

	canon, ok := byName["canon.jpg"]
	if !ok {
		t.Fatal("fixture corpus is missing canon.jpg")
	}
	if canon.Metadata.Camera != "Canon EOS R6 Mark III" || canon.Metadata.ISO != 100 ||
		canon.Metadata.ExposureTime != 1.0/80 || canon.Metadata.Resolution.Width != 6960 {
		t.Errorf("canon.jpg metadata: got %+v", canon.Metadata)
	}
	if canon.Metadata.Owner == "" || canon.Metadata.Permissions == "" || canon.Metadata.Modified.IsZero() {
		t.Errorf("canon.jpg common fields: got %+v", canon.Metadata)
	}
	for _, entry := range entries {
		if entry.Kind == core.FolderKind && !entry.IsPhotoFolder {
			t.Error("Folder with canon.jpg should be a Photo Folder")
		}
		if entry.Name == "notes.txt" && entry.Metadata.HasPhotoValues() {
			t.Error("Non-photo file should have blank Photo Metadata Fields")
		}
	}
	// Only corrupt.jpg is a read error; plain.jpg and preview-only.jpg
	// simply have no Photo metadata.
	if status := explorer.Status(); status != "Couldn't read photo details for 1 file" {
		t.Errorf("Status: got %q, want a one-line summary of corrupt.jpg", status)
	}
	if problems := explorer.MetadataProblems(); len(problems) != 1 || !strings.Contains(problems[0], "corrupt.jpg") {
		t.Errorf("MetadataProblems: got %q, want only corrupt.jpg", problems)
	}
}
