# 01: Launchable explorer shell with core ports

**What to build:** A packaged Linux app that launches and shows the Entries of a local Folder in a detail list with Name, Type and Size. This slice establishes the core domain, the FileSystem and configuration ports, their local adapters, the Fyne shell, and the two test seams. Navigation chrome and photo-specific behaviour come later.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] On launch the app opens a start Folder and lists its Folders and Files as Entries in the detail view.
- [ ] Each Entry shows Name, a human-readable Type derived from its extension, and Size.
- [ ] All filesystem access goes through the FileSystem port; core and UI code make no direct operating-system filesystem calls.
- [ ] A configuration port and local adapter exist and store data under the XDG config location, even though no preference UI exists yet.
- [ ] Packaging produces a tar.gz with a desktop entry and icon.
- [ ] Core listing behaviour is tested through a fake FileSystem, and the local adapter is tested against a small fixture directory.
