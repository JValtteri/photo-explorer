package core

// PileGlyph names the symbol shown for an Entry in a Pile preview when its
// image is not decoded. A Photo glyph is also the fallback for a Photo whose
// preview failed; core names glyphs without choosing any UI artwork.
type PileGlyph string

const (
	// PilePhotoGlyph represents a Photo.
	PilePhotoGlyph PileGlyph = "photo"
	// PileFileGlyph represents a Non-photo file.
	PileFileGlyph PileGlyph = "file"
	// PileFolderGlyph represents a Folder.
	PileFolderGlyph PileGlyph = "folder"
)

// PileTile is one part of a Pile preview. Glyph always describes the Entry;
// Image is set only when the Entry was one of the first Photos decoded by the
// Previewer. The UI shows Image when it has data and falls back to Glyph.
type PileTile struct {
	Name  string
	Glyph PileGlyph
	Image PreviewImage
}

// PilePreview is the visual shown when more than one Entry is selected. Tiles
// follow selection order: at most three Photos carry decoded images and every
// remaining Entry is represented by its glyph.
type PilePreview struct {
	Tiles []PileTile
}

func glyphFor(entry Entry) PileGlyph {
	if entry.Kind == FolderKind {
		return PileFolderGlyph
	}
	if entry.Kind == FileKind && IsPhotoName(entry.Name) {
		return PilePhotoGlyph
	}
	return PileFileGlyph
}

func clonePile(pile *PilePreview) *PilePreview {
	if pile == nil {
		return nil
	}
	cloned := &PilePreview{Tiles: append([]PileTile(nil), pile.Tiles...)}
	for i := range cloned.Tiles {
		cloned.Tiles[i].Image.Data = append([]byte(nil), cloned.Tiles[i].Image.Data...)
	}
	return cloned
}
