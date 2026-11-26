# 06: Sort and configure detail fields

**What to build:** Sorting by any displayed Metadata Field and user-controlled field profiles for the detail view.

**Blocked by:** 05: Photo metadata in the detail view.

**Status:** ready-for-agent

- [ ] Clicking a field header sorts ascending, clicking again sorts descending, and a third click restores the default order.
- [ ] Sorting uses canonical numeric values, places Entries with missing values last in both directions, and groups Folders before Files with Name sorted case-insensitively by default.
- [ ] Preferences offer separate Photo Folder and Regular Folder profiles with a checkbox list of Metadata Fields, reordering, and persisted widths.
- [ ] The profile applied to the current Folder follows its classification; profile settings alone decide which fields are shown.
- [ ] Field selection, ordering, widths and current sort are persisted in the XDG configuration and restored on restart.
- [ ] Sorting, profile selection and persistence contracts are tested at the core seam with fake configuration and metadata adapters.
