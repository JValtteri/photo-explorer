# 31: GTK4 UI — stop the old Explorer's work when switching location

**What to fix:** Switching between a local folder and a GVfs mount creates a new `core.Explorer` on a context that is never cancelled, so the old Explorer keeps reading metadata and measuring folder sizes in the background (user story 78). Found in ticket 30's parity review.

**Blocked by:** none.

**Status:** done

**Where:** `prototypes/gotk4/` only; core is unchanged (it has no Close — cancel the context the old Explorer's work runs on).

- [x] Each Explorer runs on its own cancellable context; switching location cancels the previous one before the new one starts listing.
- [x] No result from the old Explorer reaches the UI after the switch (existing `explorer != a.explorer` checks stay correct).
- [x] A smoke or unit check shows the old context is cancelled on switch.

## Comments

- Fixed: `openLocation` (main.go) gives each Explorer its own `context.WithCancel(a.ctx)` (`a.exCtx`/`a.exCancel`) and cancels the previous one before the new Explorer's `Open`. Listings (`run`, `Open`), tree `ChildFolders`, `WaitForMetadata` and the post-error `Refresh` now run on the Explorer's context, so its metadata reads and Folder Size scans stop on a switch. The `explorer != a.explorer` checks are unchanged. File operations (copy, move, trash, rename, create) still run on the app context so a switch never aborts a half-done operation; the refresh core does after an operation may therefore finish its metadata for that one Folder. Smoke step `smokeLocationSwitch` switches to `trash:///` and back and checks both old contexts are cancelled and the new one is live.
