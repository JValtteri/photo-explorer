# 02: Navigate Folders

**What to build:** Folder navigation that lets the user move around the local filesystem and see the detail list update for the current Folder.

**Blocked by:** 01: Launchable explorer shell with core ports.

**Status:** ready-for-agent

- [ ] A breadcrumb bar shows the current Folder path and each segment can be clicked to navigate to it.
- [ ] Back, Forward and Up buttons navigate history and parent Folders, and are disabled when there is nowhere to go.
- [ ] A collapsible folder tree on the left lets the user select a Folder and updates the detail list.
- [ ] Navigating away cancels any in-flight listing work for the previous Folder.
- [ ] Navigation behaviour, including cancellation, is tested at the core seam with a fake FileSystem.
