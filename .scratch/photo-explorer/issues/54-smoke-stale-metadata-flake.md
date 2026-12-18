# 54: Smoke run stability: the stale-metadata flake and the start Folder

**What to do:** The `-smoke` run failed intermittently with `checkColumns: <name> shows stale metadata` (pre-existing: a HEAD binary failed 5/5 runs starting in the home Folder). Fix the flake and make the run faster and more deterministic.

**Status:** done

- [x] The flake is fixed and repeated smoke runs pass.
- [x] Tests that write nothing to their start Folder use the project checkout instead of the home Folder.

## Comments

- Diagnosis. The flake was a race, not a data problem: `WaitForMetadata` (navigation.go) gates only the photo-metadata stream, while the child Folder size scans (childsizes.go, tickets 46/49) publish through their own listener (`OnFolderSizesChanged` → `glib.IdleAdd`, status.go). The smoke's `checkColumns` compares every row's Metadata with core's; a child Folder still `calculating` in the rows but `ready` in core (e.g. `.cargo`, `.minecraft` in the home Folder) failed the comparison. The failing Entry varied run to run, and a HEAD baseline binary failed 5/5 runs the same way, so ticket 51 did not cause it.
- Fix 1 (the flake). `whenMetadataSettled` (detail.go) now also waits for the size scans: a `waitChildSizes` helper polls `explorer.Entries()` until no Entry has `FolderSize == core.FolderSizeCalculating` (10 s deadline, ctx-aware), the same state the core tests wait on (childsizes_test.go). All smoke comparisons flow through that one gate (runSmoke, the afterShow hooks), so the whole run is stable after it. No production impact: the gate is smoke-only infrastructure.
- Fix 2 (speed, determinism). Per the user's instruction, the automated smoke tests use the project folder, not the home Folder. A smoke run never writes to its start Folder (file ops run in `os.MkdirTemp` throwaways), so with no explicit start Folder it now opens the project checkout (the Folder with go.mod, found from the binary or the working directory) instead of the home Folder: a small, static fixture, so the listing and the size scans settle faster. An explicit `-folder`/positional start Folder still wins; an installed binary run from anywhere falls back to the saved start Folder (home), as before. Photo-dependent checks (grid thumbnails, preview image, portrait.CR2 orientation) skip when the start Folder has no Photos, as they already did on a Regular Folder; run `-smoke test-data/` for that coverage, as docs/MANUAL-CHECKS.md says.
- Verified: `go vet`, the `ci` build, and repeated `-smoke` runs, SMOKE PASS each time.