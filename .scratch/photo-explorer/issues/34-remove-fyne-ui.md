# 34: Remove the Fyne UI

**What to do:** Delete the Fyne UI (`internal/ui/`, `cmd/photo-explorer/app_fyne.go`, and the headless app if it only exists because of Fyne), and drop Fyne from `go.mod`. Update README, GLOSSARY and the docs that name Fyne.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] No Fyne import is left, and `go mod tidy` removes Fyne and its indirect dependencies.
- [ ] Tests that covered behaviour still worth keeping and only lived in `internal/ui` either have an equivalent in core or GTK tests, or are listed here as dropped.
- [ ] The README build and run instructions describe the GTK4 UI and its system packages (libgtk-4-dev, libraw-dev).
- [ ] Root build, vet and tests pass.

## Comments
