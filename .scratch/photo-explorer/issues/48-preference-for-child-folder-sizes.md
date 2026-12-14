# 48: Preference to turn off child Folder sizes

**What to do:** Third slice of ticket 41. Measuring child Folders reads whole subtrees, so the user can turn it off in Preferences. It is on by default.

**Blocked by:** 46

**Status:** done

- [x] A Preferences switch (saved with the other preferences, on by default) turns child Folder size calculation on and off.
- [x] When off, no child Folder scans start, running ones stop, and Folders show a blank Size (or the listed size, as before ticket 46). Turning it on measures the shown Folder's children.
- [x] Core tests cover the preference; the Preferences smoke check covers the switch.

## Comments

- Done. New preference `SkipChildFolderSizes` (zero value = on, so older files keep it on), saved through the Explorer's merge. `Explorer.ChildFolderSizes`/`SetChildFolderSizes` in `childsizes.go`: off cancels every group's scans (other Folders' groups are dropped; finished sizes stay in the session cache), shown child Folders get the new `FolderSizeOff` state (blank Size, sorted with unknowns, 0 in selection totals) and a `FolderSizesUpdate` is published; on restarts the shown Folder's group from its kept listing, using cached sizes. While off, a Folder with child Folders has no total (status reads just "N Entries"); one with only Files still shows their total. GTK: a "Calculate Folder sizes" switch above the profile pages in Preferences. Tests in `childsizes_pref_test.go`; `smokePrefs` flips the switch off and on and checks core, the stored config, child Folder Size cells and the status bar.
