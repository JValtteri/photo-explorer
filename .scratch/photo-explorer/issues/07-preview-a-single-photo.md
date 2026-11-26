# 07: Preview a single Photo

**What to build:** A collapsible right-hand preview panel that shows an embedded JPEG preview and a configurable metadata list for a single focused Photo.

**Blocked by:** 05: Photo metadata in the detail view.

**Status:** ready-for-agent

- [ ] Focusing a single Photo shows its camera-embedded JPEG preview in the right-hand panel.
- [ ] The panel can be collapsed and reopened, and its open state and width are persisted.
- [ ] The preview panel has its own ordered, addable, removable and reorderable field list per Folder profile, independent of the detail view fields.
- [ ] Default preview fields are Date Taken, Camera, Lens, Exposure Time, ISO, Aperture and Resolution for Photo Folders, and Size, Created, Modified and Owner for Regular Folders.
- [ ] Preview metadata uses the same source precedence as the detail view; unsupported or corrupt inputs show a placeholder and a non-modal status message.
- [ ] Embedded preview extraction is tested with fixture Photos, and panel state and field selection are tested at the core seam with fake adapters.
