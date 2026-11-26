# 05: Photo metadata in the detail view

**What to build:** Photo-aware Metadata Fields in the detail view, read from standard EXIF with a LibRaw fallback, with canonical values and automatic Folder classification.

**Blocked by:** 01: Launchable explorer shell with core ports.

**Status:** resolved

- [x] Photos show Date Taken, Camera, Lens, Focal Length, Exposure Time, ISO, Aperture and Resolution where available; Folders and Non-photo files show blanks.
- [x] Common file Metadata Fields Name, Type, Size, Created, Modified, Owner and Permissions are available for every Entry.
- [x] Exposure Time is held canonically as seconds and displayed as a fraction; ISO and Aperture are held numerically; Resolution is the full image dimensions, not the preview size.
- [x] Date Taken is distinct from a File's Modified value, and Created is blank when the filesystem has no birth time.
- [x] Metadata precedence is standard EXIF first, LibRaw-normalised values second, and no value otherwise; EXIF inside embedded preview images is ignored.
- [x] A Folder is classified as a Photo Folder when at least one Photo in it yields metadata, otherwise as a Regular Folder.
- [x] Metadata work uses bounded, cancellable background workers with an in-memory cache; unsupported or corrupt files yield blank fields and a non-modal status message.
- [x] Metadata precedence, canonical values and graceful failure are tested with a checked-in EXIF/RAW fixture corpus; classification and worker behaviour are tested at the core seam with fake adapters.

## Comments

- Resolved on `ticket/05-photo-metadata`. Core owns the fifteen-field catalog, canonical values, extension-only Photo classification, a bounded cancellable worker pool with an in-memory cache, and non-modal status text. The metadata adapter reads standard EXIF/IFD0 values in pure Go and exposes an injectable `WithRawFallback` seam for LibRaw-normalised values; precedence and embedded-preview EXIF are covered by real JPEG/RAW fixtures. LibRaw itself is **not linked in this build** (no `libraw-dev`/`.pc` here): the default fallback is a documented pure-Go TIFF subset, so CR3/NEF/ARW values require a real fallback reader injected later; tests use a fake normalised reader for that seam. Verified with `go test ./...`, `go test -race ./...`, `go vet ./...`, `go build ./...`, `go build -tags ci ./...` and a headless smoke run.
