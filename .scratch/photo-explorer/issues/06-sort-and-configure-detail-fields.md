# 06: Sort and configure detail fields

**What to build:** Sorting by any displayed Metadata Field and user-controlled field profiles for the detail view.

**Blocked by:** 05: Photo metadata in the detail view.

**Status:** resolved

- [x] Clicking a field header sorts ascending, clicking again sorts descending, and a third click restores the default order.
- [x] Sorting uses canonical numeric values, places Entries with missing values last in both directions, and groups Folders before Files with Name sorted case-insensitively by default.
- [x] Preferences offer separate Photo Folder and Regular Folder profiles with a checkbox list of Metadata Fields, reordering, and persisted widths.
- [x] The profile applied to the current Folder follows its classification; profile settings alone decide which fields are shown.
- [x] Field selection, ordering, widths and current sort are persisted in the XDG configuration and restored on restart.
- [x] Sorting, profile selection and persistence contracts are tested at the core seam with fake configuration and metadata adapters.

## Comments

Implemented header sorting as an Explorer state machine (ascending → descending → default) persisted through `core.Configuration`, with canonical numeric/date/Resolution comparison, missing values last and a folders-first case-insensitive default. Added Photo Folder and Regular Folder detail profiles, a non-modal Preferences panel for field selection/order/widths, and XDG JSON restoration of the current sort and both profiles on startup. Core seam tests use fake filesystem, metadata and configuration adapters; adapter tests cover XDG persistence contracts.
