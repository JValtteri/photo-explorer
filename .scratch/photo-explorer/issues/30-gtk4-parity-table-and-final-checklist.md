# 30: GTK4 UI — parity table against the spec and final hands-on checklist

**What to build:** The review half of ticket 27, split off after its polish fixes: map every spec user story to the GTK4 UI and make sure `MANUAL-CHECKS.md` covers every feature, so the user can decide on replacing the Fyne UI.

**Blocked by:** 27.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` (separate Go module, gotk4 v0.3.1, plain GTK4 without libadwaita). Spec: `.scratch/photo-explorer/spec.md`; the Fyne UI in `internal/ui` is the behaviour reference. Drive `internal/core` and the adapters unchanged: where core lacks something, record it in the table rather than changing core.

- [ ] A parity table in this ticket's Comments maps spec user stories 1–80 to the GTK4 UI: done / missing / differs, with a short note per gap.
- [ ] `MANUAL-CHECKS.md` covers every feature for a final hands-on review (one step per user story or group of stories; no feature without a step).

## Comments

- Known gaps and differences to include in the table (found in ticket 27): window size and folder-tree visibility/width persist in a prototype-only file (`gtk4-window.json`), because core's Preferences have no field for them; a preview field edit on a single Entry is rebuilt in the UI because core has no fields-only refresh (a Pile is re-rendered); on Wayland the app icon needs an installed desktop file for the app ID; selecting a Folder shows a preview status like `open Photo …: is a Folder` from the preview adapter (check what the Fyne UI shows); open decision on defaulting to `GSK_RENDERER=cairo` (ticket 21/27 note 3) is still the user's.
