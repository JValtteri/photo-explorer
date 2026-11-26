# Photo Explorer

A Linux desktop explorer shell built with Go and Fyne. This first slice opens a
start **Folder** and lists its **Folders** and **Files** as **Entries** in a
detail view with **Name**, **Type** and **Size**. Navigation chrome,
photo-specific **Metadata Fields** and previews arrive in later tickets.

## Layout

- `internal/core` — domain types, ports and listing logic; no UI toolkit and no
  operating-system filesystem calls.
- `internal/adapters/localfs` — `FileSystem` port implementation using the
  local filesystem.
- `internal/adapters/config` — `Configuration` port implementation storing JSON
  under the XDG config location.
- `internal/ui` — Fyne detail view; reads **Entries** only through core.
- `cmd/photo-explorer` — wiring and driver selection. The `fyne` build tag
  selects the real desktop driver; the default uses a headless software driver
  for hosts without native GL/X11 libraries.

## Commands

```sh
go test ./...                         # core, local adapter and XDG config tests
go build ./...                        # builds the headless fallback everywhere
go vet ./...
```

A desktop build needs Fyne's native libraries (`libgl1-mesa-dev`,
`libx11-dev`, `libxcursor-dev`, `libxi-dev`, `libxinerama-dev`,
`libxrandr-dev`, `libxxf86vm-dev` on Debian/Ubuntu):

```sh
go build -tags fyne -o photo-explorer ./cmd/photo-explorer
./photo-explorer -folder /path/to/folder
```

If those libraries are unavailable, use the documented headless fallback. It
constructs the same Fyne shell with the software driver, prints the listed
**Entries**, and exits without opening a window:

```sh
go run ./cmd/photo-explorer -folder internal/adapters/localfs/testdata/fixture
```

Expected output starts with the **Folder** `sub`, followed by the fixture
**Files** in case-insensitive Name order.

## Packaging

```sh
./scripts/package.sh [version]         # dist/photo-explorer-<version>.tar.gz
```

The archive contains the binary, `photo-explorer.desktop` and `icon.png`.
By default the script builds the real desktop binary when `pkg-config` finds
the native libraries, otherwise it falls back to the headless binary and says
so on stderr. Force a mode with `PHOTO_EXPLORER_BUILD=desktop` or
`PHOTO_EXPLORER_BUILD=headless`.

## Configuration

There is no preference UI yet. Preferences live at
`$XDG_CONFIG_HOME/photo-explorer/preferences.json` (or
`$HOME/.config/photo-explorer/preferences.json` when `XDG_CONFIG_HOME` is
unset). `StartFolder` defaults to the user's home Folder and can be overridden
on launch with `-folder`.

## Testing seams

- Core listing is driven through a fake `core.FileSystem`, asserting the visible
  **Entries** (order, Name, Type and human-readable Size).
- The local adapter is driven from the checked-in
  `internal/adapters/localfs/testdata/fixture` directory, including a Photo-like
  extension and a nested **Folder**.
- The XDG adapter is tested with an isolated `XDG_CONFIG_HOME`.

Fyne widget-level tests are intentionally out of scope; the headless smoke run
covers shell construction.

## Notes for later tickets

- `core.Explorer.ListFolder(ctx, folder)` returns `[]core.Entry` in the default
  order (Folders first, then case-insensitive Name).
- `core.FileSystem` currently exposes `List`; add operations there rather than
  calling `os` from core or UI.
- `core.Configuration.Load/Save` uses `core.Preferences{StartFolder}`.
- Folder Size is the filesystem's stat size for now; background total-size
  calculation is a later ticket.
