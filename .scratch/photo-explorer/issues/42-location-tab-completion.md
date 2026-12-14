# 42: Tab-complete paths in the location bar

**What to do:** While editing the location (after Ctrl+L or a click on the breadcrumb), Tab completes the path like a shell: a unique folder match completes and adds `/`, and several matches complete to the longest common prefix. A second Tab could show the candidates in a popover or GtkEntryCompletion-style list.

**Blocked by:** 33

**Status:** done

- [x] Tab completes folder names for local paths, including `~`. GIO URIs complete through the same file-system port if that is easy; otherwise write down that they don't.
- [x] Tab no longer moves focus out of the entry while editing. Focus order elsewhere is unchanged.
- [x] Hidden folders complete only when the typed prefix starts with `.`.
- [x] Unit tests cover the completion logic as a pure function, and a smoke check covers Tab in the entry.

## Comments

- Done. `completeLocation`/`splitCompletion` in `internal/gtkui/location.go` are the pure completion (unit-tested in `pure_test.go`); `locationKey` and `completeLocationEntry` in `shell.go` handle Tab in the field, listing the typed Folder through a `gioFS` off the main loop. GIO URIs complete the same way when the location is mounted (names are percent-escaped); an unmounted one simply doesn't complete. `~` and `~/…` now also open (splitLocation expands them). Shift+Tab still leaves the field; pane focus order is unchanged. A Tab that cannot complete further lists the candidates in the status bar rather than a popover. Smoke: `smokeLocationTab` (`smoke_location.go`). The intermittent `gtk_widget_is_ancestor` critical is ticket 45, not this.
