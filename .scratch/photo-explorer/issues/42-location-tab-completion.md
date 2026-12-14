# 42: Tab-complete paths in the location bar

**What to do:** While editing the location (after Ctrl+L or a click on the breadcrumb), Tab completes the path like a shell: a unique folder match completes and adds `/`, and several matches complete to the longest common prefix. A second Tab could show the candidates in a popover or GtkEntryCompletion-style list.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] Tab completes folder names for local paths, including `~`. GIO URIs complete through the same file-system port if that is easy; otherwise write down that they don't.
- [ ] Tab no longer moves focus out of the entry while editing. Focus order elsewhere is unchanged.
- [ ] Hidden folders complete only when the typed prefix starts with `.`.
- [ ] Unit tests cover the completion logic as a pure function, and a smoke check covers Tab in the entry.

## Comments
