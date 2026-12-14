# 48: Preference to turn off child Folder sizes

**What to do:** Third slice of ticket 41. Measuring child Folders reads whole subtrees, so the user can turn it off in Preferences. It is on by default.

**Blocked by:** 46

**Status:** ready-for-agent

- [ ] A Preferences switch (saved with the other preferences, on by default) turns child Folder size calculation on and off.
- [ ] When off, no child Folder scans start, running ones stop, and Folders show a blank Size (or the listed size, as before ticket 46). Turning it on measures the shown Folder's children.
- [ ] Core tests cover the preference; the Preferences smoke check covers the switch.

## Comments
