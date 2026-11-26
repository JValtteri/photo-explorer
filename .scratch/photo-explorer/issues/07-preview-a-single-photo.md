# 07: Preview a single Photo

**What to build:** A collapsible right-hand preview panel that shows an embedded JPEG preview and a configurable metadata list for a single focused Photo.

**Blocked by:** 05: Photo metadata in the detail view.

**Status:** resolved

- [x] Focusing a single Photo shows its camera-embedded JPEG preview in the right-hand panel.
- [x] The panel can be collapsed and reopened, and its open state and width are persisted.
- [x] The preview panel has its own ordered, addable, removable and reorderable field list per Folder profile, independent of the detail view fields.
- [x] Default preview fields are Date Taken, Camera, Lens, Exposure Time, ISO, Aperture and Resolution for Photo Folders, and Size, Created, Modified and Owner for Regular Folders.
- [x] Preview metadata uses the same source precedence as the detail view; unsupported or corrupt inputs show a placeholder and a non-modal status message.
- [x] Embedded preview extraction is tested with fixture Photos, and panel state and field selection are tested at the core seam with fake adapters.

## Comments

- Added a `Previewer` port with an embedded-JPEG adapter and a core `PreviewPanel` holding panel state and independent per-profile field lists. The metadata shown is the focused Entry's already-merged Metadata, so precedence matches the detail view. The explicit `PreviewDeveloped` mode and `WithDeveloper` leave ticket 08 a stable seam. Verified with `go test ./...`, `-race`, both builds, `go vet`, and a headless smoke run.
