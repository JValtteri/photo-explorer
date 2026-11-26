# 01: Launchable explorer shell with core ports

**What to build:** A packaged Linux app that launches and shows the Entries of a local Folder in a detail list with Name, Type and Size. This slice establishes the core domain, the FileSystem and configuration ports, their local adapters, the Fyne shell, and the two test seams. Navigation chrome and photo-specific behaviour come later.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] On launch the app opens a start Folder and lists its Folders and Files as Entries in the detail view.
- [x] Each Entry shows Name, a human-readable Type derived from its extension, and Size.
- [x] All filesystem access goes through the FileSystem port; core and UI code make no direct operating-system filesystem calls.
- [x] A configuration port and local adapter exist and store data under the XDG config location, even though no preference UI exists yet.
- [x] Packaging produces a tar.gz with a desktop entry and icon.
- [x] Core listing behaviour is tested through a fake FileSystem, and the local adapter is tested against a small fixture directory.

## Comments

- Landed the Go module with `internal/core` (Entry/Kind, FileSystem and Configuration ports, Explorer listing with extension-derived Type and human-readable Size), `internal/adapters/localfs`, `internal/adapters/config` (XDG JSON), and a Fyne `internal/ui` detail view wired from `cmd/photo-explorer`.
- Added core tests over a fake FileSystem, local adapter tests over a checked-in fixture directory, and an isolated-XDG configuration test. `go test ./...` and `go build ./...` pass.
- Added `scripts/package.sh` producing a tar.gz with the binary, `.desktop` entry and icon, plus README build/run/test/package and headless smoke-test guidance.
- Caveat: this host lacks GL/X11 development libraries, so the real `-tags fyne` desktop build cannot be compiled here. The default build uses Fyne's software driver as a documented headless fallback; the packaging script auto-detects and reports that fallback.
