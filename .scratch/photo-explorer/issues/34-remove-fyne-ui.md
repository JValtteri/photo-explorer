# 34: Remove the Fyne UI

**What to do:** Delete the Fyne UI (`internal/ui/`, `cmd/photo-explorer/app_fyne.go`, and the headless app if it only exists because of Fyne), and drop Fyne from `go.mod`. Update README, GLOSSARY and the docs that name Fyne.

**Blocked by:** 33

**Status:** done

- [x] No Fyne import is left, and `go mod tidy` removes Fyne and its indirect dependencies.
- [x] Tests that covered behaviour still worth keeping and only lived in `internal/ui` either have an equivalent in core or GTK tests, or are listed here as dropped.
- [x] The README build and run instructions describe the GTK4 UI and its system packages (libgtk-4-dev, libraw-dev).
- [x] Root build, vet and tests pass.

## Comments

Deleted `internal/ui/` and `cmd/photo-explorer-fyne/` (the Fyne app and its headless driver; `cmd/photo-explorer` never had Fyne code). `go mod tidy` dropped `fyne.io/fyne/v2` and 30 indirect modules. Removed tests and their equivalents:
- `TestShellUpdatesRowsInPlaceAsMetadataArrives`: core `TestSortByMetadataFieldStaysCorrectAsValuesArrive` and `TestMetadataArrivesInBatchesFromBoundedWorkers`; GTK `-smoke` checks rows get metadata and that the selection survives a re-sort.
- `TestPreviewSplitPersistsDraggedWidth`: core `TestPreviewPanelPersistsOpenStateAndWidthAcrossReload`; GTK `-smoke` (`smoke_preview.go`) drags the divider and checks the stored width and the hide/restore width.
- `TestNewShellRequiresCurrentApp`, `TestBinaryStartsWithoutFyneError`: dropped, Fyne-specific (the GTK `-smoke` run covers startup).
README now documents the GTK4 build/run (libgtk-4-dev, libraw-dev); ADR 0001 is marked superseded; MANUAL-CHECKS no longer compares against the Fyne app. `scripts/package.sh` only lost the `fyne` tag and the headless mode and now builds `./cmd/photo-explorer`; `release.yml` still installs the old GL/X11 packages and lacks libgtk-4-dev (ticket 35). Build, `-tags ci` build, vet and tests pass.
