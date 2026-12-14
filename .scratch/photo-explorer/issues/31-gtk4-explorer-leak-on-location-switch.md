# 31: GTK4 UI — stop the old Explorer's work when switching location

**What to fix:** Switching between a local folder and a GVfs mount creates a new `core.Explorer` on a context that is never cancelled, so the old Explorer keeps reading metadata and measuring folder sizes in the background (user story 78). Found in ticket 30's parity review.

**Blocked by:** none.

**Status:** ready-for-agent

**Where:** `prototypes/gotk4/` only; core is unchanged (it has no Close — cancel the context the old Explorer's work runs on).

- [ ] Each Explorer runs on its own cancellable context; switching location cancels the previous one before the new one starts listing.
- [ ] No result from the old Explorer reaches the UI after the switch (existing `explorer != a.explorer` checks stay correct).
- [ ] A smoke or unit check shows the old context is cancelled on switch.

## Comments
