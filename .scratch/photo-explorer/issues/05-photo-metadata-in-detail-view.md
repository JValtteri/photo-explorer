# 05: Photo metadata in the detail view

**What to build:** Photo-aware Metadata Fields in the detail view, read from standard EXIF with a LibRaw fallback, with canonical values and automatic Folder classification.

**Blocked by:** 01: Launchable explorer shell with core ports.

**Status:** ready-for-agent

- [ ] Photos show Date Taken, Camera, Lens, Focal Length, Exposure Time, ISO, Aperture and Resolution where available; Folders and Non-photo files show blanks.
- [ ] Common file Metadata Fields Name, Type, Size, Created, Modified, Owner and Permissions are available for every Entry.
- [ ] Exposure Time is held canonically as seconds and displayed as a fraction; ISO and Aperture are held numerically; Resolution is the full image dimensions, not the preview size.
- [ ] Date Taken is distinct from a File's Modified value, and Created is blank when the filesystem has no birth time.
- [ ] Metadata precedence is standard EXIF first, LibRaw-normalised values second, and no value otherwise; EXIF inside embedded preview images is ignored.
- [ ] A Folder is classified as a Photo Folder when at least one Photo in it yields metadata, otherwise as a Regular Folder.
- [ ] Metadata work uses bounded, cancellable background workers with an in-memory cache; unsupported or corrupt files yield blank fields and a non-modal status message.
- [ ] Metadata precedence, canonical values and graceful failure are tested with a checked-in EXIF/RAW fixture corpus; classification and worker behaviour are tested at the core seam with fake adapters.
