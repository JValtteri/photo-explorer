# 30: GTK4 UI — parity table against the spec and final hands-on checklist

**What to build:** The review half of ticket 27, split off after its polish fixes: map every spec user story to the GTK4 UI and make sure `MANUAL-CHECKS.md` covers every feature, so the user can decide on replacing the Fyne UI.

**Blocked by:** 27.

**Status:** ready-for-human

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita). Spec: `.scratch/photo-explorer/spec.md`; the Fyne UI in `internal/ui` is the behaviour reference. Drive `internal/core` and the adapters unchanged: where core lacks something, record it in the table rather than changing core.

- [x] A parity table in this ticket's Comments maps spec user stories 1–80 to the GTK4 UI: done / missing / differs, with a short note per gap.
- [x] `MANUAL-CHECKS.md` covers every feature for a final hands-on review (one step per user story or group of stories; no feature without a step).

## Comments

- Known gaps and differences to include in the table (found in ticket 27): window size and folder-tree visibility/width persist in a prototype-only file (`gtk4-window.json`), because core's Preferences have no field for them; a preview field edit on a single Entry is rebuilt in the UI because core has no fields-only refresh (a Pile is re-rendered); on Wayland the app icon needs an installed desktop file for the app ID; selecting a Folder shows a preview status like `open Photo …: is a Folder` from the preview adapter (check what the Fyne UI shows); open decision on defaulting to `GSK_RENDERER=cairo` (ticket 21/27 note 3) is still the user's.

- Agent (2026-12-14): Parity review done from the code (`prototypes/gotk4/*.go` against the spec, `internal/ui` and `internal/core`); `go test .` in the prototype passes. Result: **73 done, 6 differs, 1 missing** (stories 1–80). `MANUAL-CHECKS.md` gained steps 40–45 (size grace period, Metadata Field values, preview formats/broken files/cache, preferences location and adapters, packaging, the decision) and an intro naming the human-checked steps (5, 6, 7, 10 passed; 11 failed for lack of `gvfs-backends`); all other steps are unchecked. Status stays ready-for-human until you run the checks.

  | Stories | GTK4 | Note | Steps |
  |---|---|---|---|
  | 1 | done | `GtkApplicationWindow`. Open decision: default `GSK_RENDERER=cairo` for crisp text at fractional scale. | 1, 16, 17, 38, 45 |
  | 2–3 | done | Crumbs + Ctrl+L location field; Back/Forward/Up with sensitivity from core, Alt+arrows, Backspace. | 12, 13 |
  | 4 | differs | Collapsible (F9, button). Roots are Home and `/` (Fyne: the current Folder's children). Visibility/width persist in prototype-only `gtk4-window.json`; core's Preferences have no field (Fyne does not persist them). | 18–20, 37 |
  | 5–8 | done | Core listing; blank fields via `FieldText`; icons from `g_content_type_guess` by Name only. | 14, 21, 41 |
  | 9–11 | done | Name popover instead of Fyne's name bar; invalid names go to the status bar. | 31 |
  | 12–13 | differs | Copy/Cut/Paste use the desktop clipboard (interop with Dolphin/Nautilus, KDE cut format); Fyne arms an in-app pending operation only. Drag moves too. | 4, 8, 9, 32 |
  | 14–15 | done | `g_file_trash`; core's `DeleteConfirmation` as the only modal dialog. 14 human-checked. | 10, 33 |
  | 16–17 | done | `GtkPopoverMenu` with accels; same keys as Fyne plus Ctrl+A, Enter, F5, F9, F11, Ctrl+, . | 30, 32 |
  | 18–20 | done | One list-wide drop target; action from the drop's offered actions. 19–20 human-checked; drop on tree rows too. | 4–7, 20 |
  | 21–27 | done | `StatusSummary` via `OnStatusChanged`; grace/restart logic is core's. | 15, 39, 40 |
  | 28–29, 31–35 | done | Values and formatting from core/metadata adapter; numeric columns right-aligned. | 21, 41 |
  | 30 | differs | GIO adapter builds Permissions from `unix::mode` bits only: no setuid/setgid/sticky or symlink letters (localfs uses Go's `FileMode.String`, e.g. `/tmp` shows `drwxrwxrwx` instead of `dtrwxrwxrwx`). | 41 |
  | 36 | done | `time::created` (statx btime); blank when absent. Whole seconds only. | 41 |
  | 37–41 | done | Header click → `ClickFieldHeader`; the arrow mirrors core's 3-state cycle. | 3, 41 |
  | 42–46 | done | Header chooser, header drag, Preferences window; widths by dragging only (Fyne also has a numeric width entry); same XDG file as Fyne. | 22, 23, 34 |
  | 47–51 | done | Columns switch once when the first Photo's metadata arrives (ticket 29). | 21, 35 |
  | 52–53 | done | `GtkPaned`, F11/button; open state and width through core, shared with Fyne. | 28 |
  | 54–58 | done | Edited in the Preferences window (Fyne: inline in the panel). A field edit on a single Entry rebuilds the field list in the UI, since core has no fields-only refresh. | 34 |
  | 59–64 | done | Core `PreviewPanel` + preview/raw adapters; JPEG bytes to `GdkTexture` off the main loop. 62 needs the LibRaw build (`-tags ci` keeps embedded previews only). A selected Folder shows `preview …: open Photo …: is a Folder` under the preview, same as Fyne (shared cosmetic gap). | 25, 26, 42 |
  | 65–71 | done | Core Pile (3 decoded, glyphs) and aggregation; rows keep their own values. | 27, 41 |
  | 72–73 | done | Metadata failures in the status bar; delete confirmation is the only app modal (a GVfs mount password dialog is GTK's, beyond spec). | 33, 39, 42 |
  | 74–75 | done | Same XDG config adapter; GIO `FileSystem` adapter also serves sftp/smb/davs via GVfs (needs `gvfs-backends` on KDE). | 11, 23, 43 |
  | 76 | differs | `winstate.go` reads/writes `gtk4-window.json` and the icon cache with `os` directly (no Entry operations); Fyne's UI has no `os` calls. | 43 |
  | 77, 79 | done | Core's bounded workers and preview cache; stale results dropped on the main loop. | 17, 25, 35, 42 |
  | 78 | differs | Within one Explorer, done. Bug: switching to another root (local ↔ GVfs mount) creates a new `core.Explorer` with the never-cancelled `context.Background()`; the old one's metadata stream and Folder size scan run on (results are dropped). Core has no `Close`. | 35 |
  | 80 | missing | No tar.gz, desktop entry or installed icon for the GTK4 UI; on Wayland the app icon needs a desktop file named after the app ID. | 37, 44 |

  Gaps worth a ticket if GTK4 is adopted: packaging + desktop file (80); cancel or close the old Explorer on a root switch (78); window/tree state in core Preferences instead of `gtk4-window.json` (4, 76); full Permissions string in the GIO adapter (30).
